package resource_s3_bucket

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
)

const (
	navTimeout     = 45 * time.Second
	elementTimeout = 30 * time.Second
	settleDelay    = 2 * time.Second
)

// Config is everything the provider block resolved (with env fallbacks).
type Config struct {
	UserDataDir   string
	Headless      bool
	Username      string
	Password      string
	DefaultRegion string
	ScreenshotDir string
}

// Client owns one Chrome browser shared by every resource operation.
// The browser is launched lazily so `terraform validate` and plans that
// touch no clickops resources don't open a window.
type Client struct {
	cfg Config

	mu      sync.Mutex
	browser *rod.Browser
}

func NewClient(cfg Config) *Client {
	return &Client{cfg: cfg}
}

func (c *Client) DefaultRegion() string {
	return c.cfg.DefaultRegion
}

func (c *Client) getBrowser() (*rod.Browser, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.browser != nil {
		return c.browser, nil
	}

	l := launcher.New().
		Headless(c.cfg.Headless).
		Leakless(true)

	// Prefer the locally installed Chrome over rod's downloaded Chromium —
	// a real logged-in profile only means anything to the real Chrome.
	if binPath, ok := launcher.LookPath(); ok {
		l = l.Bin(binPath)
	}
	if dir := expandHome(c.cfg.UserDataDir); dir != "" {
		// Chrome must not already be running with this profile, or the
		// launch silently attaches to nothing and times out.
		l = l.UserDataDir(dir)
	}

	controlURL, err := l.Launch()
	if err != nil {
		return nil, fmt.Errorf("launching Chrome: %w (is Chrome already running with this profile?)", err)
	}

	b := rod.New().ControlURL(controlURL)
	if err := b.Connect(); err != nil {
		return nil, fmt.Errorf("connecting to Chrome over CDP: %w", err)
	}
	c.browser = b
	return b, nil
}

// CreateBucket drives the console's "Create bucket" form and returns the
// bucket ARN scraped from the bucket's properties page.
func (c *Client) CreateBucket(ctx context.Context, name, region string) (arn string, err error) {
	page, err := c.newPage(ctx)
	if err != nil {
		return "", err
	}
	defer page.Close()
	defer c.screenshotOnFailure(page, "create-"+name, &err)

	createURL := fmt.Sprintf("https://%s.console.aws.amazon.com/s3/bucket/create?region=%s",
		region, url.QueryEscape(region))
	if err := c.open(page, createURL); err != nil {
		return "", err
	}

	// Type the bucket name. Selector fallbacks, newest console layout first.
	nameInput, err := firstVisible(page, elementTimeout,
		`input[name="general-configuration.bucketName"]`,
		`input[placeholder="myawsbucket"]`,
		`input[id*="bucketName"]`,
		`form input[type="text"]`,
	)
	if err != nil {
		return "", fmt.Errorf("finding the 'Bucket name' field: %w", err)
	}
	if err := typeInto(nameInput, name); err != nil {
		return "", fmt.Errorf("typing the bucket name: %w", err)
	}

	// The moment of truth: click "Create bucket" (the submit at the bottom,
	// not the nav breadcrumb).
	if err := clickButton(page, `^\s*Create bucket\s*$`); err != nil {
		return "", fmt.Errorf("clicking 'Create bucket': %w", err)
	}

	// Success navigates back to the bucket list; failure surfaces an inline
	// alert on the form (name taken, invalid, etc).
	if err := waitForOutcome(page, navTimeout, "/s3/buckets"); err != nil {
		return "", fmt.Errorf("after clicking 'Create bucket': %w", err)
	}

	// Scrape the ARN off the properties page, as promised. If the console
	// DOM has shifted under us, fall back to constructing it — S3 ARNs are
	// mercifully deterministic.
	arn, scrapeErr := c.scrapeARN(page, name, region)
	if scrapeErr != nil {
		arn = "arn:aws:s3:::" + name
	}
	return arn, nil
}

// BucketExists filters the console's bucket list by name and scrapes the DOM
// for a row with that exact name. No s3:ListBuckets was harmed.
func (c *Client) BucketExists(ctx context.Context, name, region string) (exists bool, err error) {
	page, err := c.newPage(ctx)
	if err != nil {
		return false, err
	}
	defer page.Close()
	defer c.screenshotOnFailure(page, "read-"+name, &err)

	listURL := fmt.Sprintf("https://%s.console.aws.amazon.com/s3/buckets?region=%s",
		region, url.QueryEscape(region))
	if err := c.open(page, listURL); err != nil {
		return false, err
	}

	search, err := firstVisible(page, elementTimeout,
		`input[placeholder*="Find buckets"]`,
		`input[type="search"]`,
	)
	if err != nil {
		return false, fmt.Errorf("finding the bucket search box (did the list even load?): %w", err)
	}
	if err := typeInto(search, name); err != nil {
		return false, fmt.Errorf("typing into the bucket search box: %w", err)
	}
	time.Sleep(settleDelay) // let the client-side filter catch up

	// A link whose text is exactly the bucket name = the bucket's row.
	el, findErr := page.Timeout(10 * time.Second).
		ElementR("a", "^"+regexp.QuoteMeta(name)+"$")
	if findErr == nil && el != nil {
		return true, nil
	}
	return false, nil
}

// DeleteBucket drives the console's delete-confirmation page: type the bucket
// name into the "are you sure" field, click "Delete bucket".
func (c *Client) DeleteBucket(ctx context.Context, name, region string) (err error) {
	page, err := c.newPage(ctx)
	if err != nil {
		return err
	}
	defer page.Close()
	defer c.screenshotOnFailure(page, "delete-"+name, &err)

	deleteURL := fmt.Sprintf("https://%s.console.aws.amazon.com/s3/bucket/%s/delete?region=%s",
		region, url.PathEscape(name), url.QueryEscape(region))
	if err := c.open(page, deleteURL); err != nil {
		return err
	}

	confirm, err := firstVisible(page, elementTimeout,
		`input[placeholder*="bucket name"]`,
		`input[name="confirmation"]`,
		`form input[type="text"]`,
	)
	if err != nil {
		return fmt.Errorf("finding the delete confirmation field: %w", err)
	}
	if err := typeInto(confirm, name); err != nil {
		return fmt.Errorf("typing the confirmation bucket name: %w", err)
	}

	if err := clickButton(page, `^\s*Delete bucket\s*$`); err != nil {
		return fmt.Errorf("clicking 'Delete bucket': %w", err)
	}

	if err := waitForOutcome(page, navTimeout, "/s3/buckets"); err != nil {
		return fmt.Errorf("after clicking 'Delete bucket' (is the bucket empty? the console refuses to delete non-empty buckets): %w", err)
	}
	return nil
}

// --- page plumbing -----------------------------------------------------

func (c *Client) newPage(ctx context.Context) (*rod.Page, error) {
	b, err := c.getBrowser()
	if err != nil {
		return nil, err
	}
	page, err := b.Page(proto.TargetCreateTarget{URL: "about:blank"})
	if err != nil {
		return nil, fmt.Errorf("opening a browser tab: %w", err)
	}
	return page.Context(ctx), nil
}

// open navigates, waits for load, and deals with the sign-in redirect.
func (c *Client) open(page *rod.Page, target string) error {
	if err := page.Timeout(navTimeout).Navigate(target); err != nil {
		return fmt.Errorf("navigating to %s: %w", target, err)
	}
	if err := page.Timeout(navTimeout).WaitLoad(); err != nil {
		return fmt.Errorf("waiting for %s to load: %w", target, err)
	}
	if err := c.ensureSignedIn(page); err != nil {
		return err
	}
	// If sign-in bounced us somewhere else, go back to where we wanted.
	if info, err := page.Info(); err == nil && !strings.HasPrefix(info.URL, target) {
		if err := page.Timeout(navTimeout).Navigate(target); err != nil {
			return fmt.Errorf("re-navigating to %s after sign-in: %w", target, err)
		}
		if err := page.Timeout(navTimeout).WaitLoad(); err != nil {
			return fmt.Errorf("waiting for %s after sign-in: %w", target, err)
		}
	}
	return nil
}

// ensureSignedIn detects the console's sign-in redirect. The happy path is a
// chrome_user_data_dir profile that's already logged in, in which case this
// is a no-op. The unhappy path best-effort fills the IAM sign-in form, which
// is exactly as fragile as the README says it is.
func (c *Client) ensureSignedIn(page *rod.Page) error {
	info, err := page.Info()
	if err != nil {
		return fmt.Errorf("reading page URL: %w", err)
	}
	if !strings.Contains(info.URL, "signin.aws.amazon.com") {
		return nil
	}

	if c.cfg.Username == "" || c.cfg.Password == "" {
		return fmt.Errorf(
			"the console redirected to sign-in (%s) and no credentials are configured; "+
				"log into the AWS console once in the Chrome profile pointed to by "+
				"chrome_user_data_dir, or set CLICKOPS_AWS_CONSOLE_USERNAME / "+
				"CLICKOPS_AWS_CONSOLE_PASSWORD for the fragile form-fill path",
			info.URL)
	}

	// Best-effort IAM-user form fill. Will not survive MFA, WAF challenges,
	// or AWS renaming a field, and that is by design — see README "Auth".
	if user, err := firstVisible(page, 10*time.Second, `#username`, `input[name="username"]`); err == nil {
		if err := typeInto(user, c.cfg.Username); err != nil {
			return fmt.Errorf("typing username: %w", err)
		}
	}
	if pass, err := firstVisible(page, 10*time.Second, `#password`, `input[type="password"]`); err == nil {
		if err := typeInto(pass, c.cfg.Password); err != nil {
			return fmt.Errorf("typing password: %w", err)
		}
	}
	if btn, err := firstVisible(page, 10*time.Second, `#signin_button`, `button[type="submit"]`); err == nil {
		if err := btn.Click(proto.InputMouseButtonLeft, 1); err != nil {
			return fmt.Errorf("clicking sign in: %w", err)
		}
	}
	if err := page.Timeout(navTimeout).WaitLoad(); err != nil {
		return fmt.Errorf("waiting for sign-in to complete: %w", err)
	}

	info, err = page.Info()
	if err != nil {
		return fmt.Errorf("reading page URL after sign-in: %w", err)
	}
	if strings.Contains(info.URL, "signin.aws.amazon.com") {
		return fmt.Errorf("still on the sign-in page after submitting credentials — "+
			"MFA prompt, WAF challenge, or wrong credentials (current URL: %s)", info.URL)
	}
	return nil
}

// scrapeARN opens the bucket's properties tab and pulls the ARN out of the DOM.
func (c *Client) scrapeARN(page *rod.Page, name, region string) (string, error) {
	propsURL := fmt.Sprintf("https://%s.console.aws.amazon.com/s3/buckets/%s?region=%s&tab=properties",
		region, url.PathEscape(name), url.QueryEscape(region))
	if err := page.Timeout(navTimeout).Navigate(propsURL); err != nil {
		return "", err
	}
	if err := page.Timeout(navTimeout).WaitLoad(); err != nil {
		return "", err
	}
	el, err := page.Timeout(15 * time.Second).ElementR("div,span,code", `arn:aws:s3:::`)
	if err != nil {
		return "", fmt.Errorf("no element containing an S3 ARN appeared: %w", err)
	}
	text, err := el.Text()
	if err != nil {
		return "", err
	}
	m := regexp.MustCompile(`arn:aws:s3:::[a-z0-9.\-]+`).FindString(text)
	if m == "" {
		return "", fmt.Errorf("element text %q did not contain an S3 ARN", text)
	}
	return m, nil
}

// screenshotOnFailure decorates *err with a screenshot path, because a PNG of
// the console mid-tantrum beats any error string.
func (c *Client) screenshotOnFailure(page *rod.Page, label string, errp *error) {
	if *errp == nil || c.cfg.ScreenshotDir == "" {
		return
	}
	if path, snapErr := c.snap(page, label); snapErr == nil {
		*errp = fmt.Errorf("%w (screenshot: %s)", *errp, path)
	}
}

func (c *Client) snap(page *rod.Page, label string) (string, error) {
	dir := expandHome(c.cfg.ScreenshotDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	data, err := page.Screenshot(false, nil)
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, fmt.Sprintf("%s-%d.png", sanitize(label), time.Now().Unix()))
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", err
	}
	return path, nil
}

// --- element helpers ----------------------------------------------------

// firstVisible polls a list of selector fallbacks until one is visible.
// The console's DOM has no SemVer; redundancy is the only defense.
func firstVisible(page *rod.Page, timeout time.Duration, selectors ...string) (*rod.Element, error) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		for _, sel := range selectors {
			el, err := page.Sleeper(rod.NotFoundSleeper).Element(sel)
			if err != nil {
				continue
			}
			if visible, _ := el.Visible(); visible {
				return el, nil
			}
		}
		time.Sleep(250 * time.Millisecond)
	}
	return nil, fmt.Errorf("none of %v became visible within %s (the console DOM may have changed — it does that)", selectors, timeout)
}

func typeInto(el *rod.Element, text string) error {
	if err := el.ScrollIntoView(); err != nil {
		return err
	}
	if err := el.Click(proto.InputMouseButtonLeft, 1); err != nil {
		return err
	}
	if err := el.SelectAllText(); err != nil {
		return err
	}
	return el.Input(text)
}

func clickButton(page *rod.Page, textPattern string) error {
	btn, err := page.Timeout(elementTimeout).ElementR(`button[type="submit"]`, textPattern)
	if err != nil {
		btn, err = page.Timeout(10 * time.Second).ElementR("button", textPattern)
		if err != nil {
			return fmt.Errorf("no button matching %s: %w", textPattern, err)
		}
	}
	if err := btn.ScrollIntoView(); err != nil {
		return err
	}
	return btn.Click(proto.InputMouseButtonLeft, 1)
}

// waitForOutcome waits until the page lands on successPathFragment, or an
// error alert appears, whichever comes first.
func waitForOutcome(page *rod.Page, timeout time.Duration, successPathFragment string) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if info, err := page.Info(); err == nil {
			u, parseErr := url.Parse(info.URL)
			if parseErr == nil && strings.Contains(u.Path, successPathFragment) {
				return nil
			}
		}
		if alert, err := page.Sleeper(rod.NotFoundSleeper).Element(`[role="alert"]`); err == nil {
			if visible, _ := alert.Visible(); visible {
				text, _ := alert.Text()
				text = strings.TrimSpace(text)
				if text != "" && !strings.EqualFold(text, "loading") {
					return fmt.Errorf("the console showed an error: %s", text)
				}
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
	return fmt.Errorf("timed out after %s waiting to land on %q", timeout, successPathFragment)
}

// --- misc ----------------------------------------------------------------

func expandHome(p string) string {
	if p == "" || !strings.HasPrefix(p, "~") {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return p
	}
	return filepath.Join(home, strings.TrimPrefix(p, "~"))
}

func sanitize(s string) string {
	return regexp.MustCompile(`[^a-zA-Z0-9._-]+`).ReplaceAllString(s, "_")
}
