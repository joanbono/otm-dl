package internal

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/briandowns/spinner"
	"github.com/fatih/color"
	"github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

const (
	defaultConfigRelPath = ".otm-dl/config.yaml"
	opentopoBaseURL      = "https://garmin.opentopomap.org"
	defaultContinent     = "europe"
	defaultUserAgent     = "otm-dl/1.0"
	// ❌ REMOVED: spinnerStyle = spinner.WithSpinner("⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏")
)

type CountryOptions struct {
	Garmin   bool `yaml:"garmin"`
	Contour  bool `yaml:"contour"`
	Basecamp bool `yaml:"basecamp"`
}

type Config struct {
	Country map[string]CountryOptions `yaml:"country"`
}

var (
	CfgPath string
	OutDir  string
	Debug   bool
)

func NewDownloadCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "download",
		Short:   "Download OpenTopoMap files according to configuration",
		Aliases: []string{"dl"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if Debug {
				logrus.SetLevel(logrus.DebugLevel)
			}

			logrus.WithField("config", getConfigPath()).Info("Loading configuration")

			conf, err := loadConfig()
			if err != nil {
				return err
			}

			outputDir, err := getOutputDir()
			if err != nil {
				return err
			}
			logrus.Infof("Output directory: %s", outputDir)

			lastDate, err := fetchLastUpdateDate()
			if err != nil {
				return fmt.Errorf("failed to fetch last update date: %w", err)
			}
			if err := writeLastDownloadDate(lastDate); err != nil {
				return fmt.Errorf("failed to write last download date: %w", err)
			}
			color.Green("✓ Recorded last update: %s", lastDate)

			logrus.Infof("Processing %d countries", len(conf.Country))
			return downloadFromConfig(conf, outputDir)
		},
	}
	cmd.PersistentFlags().StringVarP(&CfgPath, "config", "c", "", "Path to config file")
	cmd.PersistentFlags().StringVarP(&OutDir, "out", "o", "", "Output directory")
	return cmd
}

func getConfigPath() string {
	if CfgPath != "" {
		return CfgPath
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, defaultConfigRelPath)
}

func getOutputDir() (string, error) {
	if OutDir != "" {
		if err := os.MkdirAll(OutDir, 0o755); err != nil {
			return "", fmt.Errorf("cannot create output directory: %w", err)
		}
		return OutDir, nil
	}
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return wd, nil
}

func loadConfig() (*Config, error) {
	cfgPath := getConfigPath()
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		return nil, fmt.Errorf("cannot read config file %s: %w", cfgPath, err)
	}

	var cfgSlice []Config
	if err := yaml.Unmarshal(data, &cfgSlice); err != nil {
		var single Config
		if err2 := yaml.Unmarshal(data, &single); err2 != nil {
			return nil, fmt.Errorf("cannot parse config YAML: %w", err)
		}
		cfgSlice = []Config{single}
	}

	final := &Config{Country: map[string]CountryOptions{}}
	for _, c := range cfgSlice {
		for k, v := range c.Country {
			final.Country[strings.ToLower(k)] = v
		}
	}

	if len(final.Country) == 0 {
		return nil, errors.New("no countries defined in configuration")
	}

	logrus.Infof("Configuration loaded successfully (%d countries)", len(final.Country))
	return final, nil
}

func downloadFromConfig(cfg *Config, out string) error {
	var errorsCount int
	for countryName, opts := range cfg.Country {
		normalized, err := normalizeCountryName(countryName)
		if err != nil {
			logrus.Warnf("⚠️ Skipping invalid country '%s': %v", countryName, err)
			errorsCount++
			continue
		}

		logrus.Debugf("Processing country '%s' (%s)", countryName, normalized)

		countrySlug := normalized
		downloadedAnything := false

		if opts.Garmin {
			url := fmt.Sprintf("%s/%s/%s/otm-%s.zip", opentopoBaseURL, defaultContinent, countrySlug, countrySlug)
			if err := downloadFileWithSpinner(url, out, fmt.Sprintf("OpenTopoMap for %s", countryName)); err == nil {
				downloadedAnything = true
			} else {
				logrus.Warnf("Failed to download Garmin map for %s: %v", countryName, err)
				errorsCount++
			}
		}

		if opts.Contour {
			url := fmt.Sprintf("%s/%s/%s/otm-%s-contours.zip", opentopoBaseURL, defaultContinent, countrySlug, countrySlug)
			if err := downloadFileWithSpinner(url, out, fmt.Sprintf("Contours for %s", countryName)); err == nil {
				downloadedAnything = true
			} else {
				logrus.Warnf("Failed to download contours for %s: %v", countryName, err)
				errorsCount++
			}
		}

		if opts.Basecamp {
			url := fmt.Sprintf("%s/%s/%s/otm-%s-basecamp.zip", opentopoBaseURL, defaultContinent, countrySlug, countrySlug)
			if err := downloadFileWithSpinner(url, out, fmt.Sprintf("Basecamp for %s", countryName)); err == nil {
				downloadedAnything = true
			} else {
				logrus.Warnf("Failed to download Basecamp map for %s: %v", countryName, err)
				errorsCount++
			}
		}

		if !downloadedAnything {
			logrus.Warnf("No maps configured for download for country '%s'", countryName)
		}
	}

	if errorsCount > 0 {
		logrus.Warnf("Completed with %d warnings (some downloads skipped)", errorsCount)
	} else {
		color.Green("✓ All downloads completed successfully")
	}

	return nil
}

func normalizeCountryName(name string) (string, error) {
	n := strings.TrimSpace(strings.ToLower(name))

	special := map[string]string{
		"bosnia and herzegovina": "bosnia-herzegovina",
		"czech republic":         "czech-republic",
		"united kingdom":         "great-britain",
		"andorra":                "andorra",
		"spain":                  "spain",
	}

	if slug, ok := special[n]; ok {
		return slug, nil
	}

	slug := strings.ReplaceAll(n, " ", "-")
	if slug == "" {
		return "", fmt.Errorf("invalid country name")
	}
	return slug, nil
}

// ✅ WITH SPINNER
func downloadFileWithSpinner(url, outDir, description string) error {
	s := spinner.New(spinner.CharSets[14], 100*time.Millisecond)
	s.Prefix = fmt.Sprintf("Downloading %s ", description)
	s.Start()

	resp, err := http.Get(url)
	if err != nil {
		s.Stop()
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		s.Stop()
		return fmt.Errorf("file not found")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		s.Stop()
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	parts := strings.Split(resp.Request.URL.Path, "/")
	filename := parts[len(parts)-1]
	dstPath := filepath.Join(outDir, filename)

	out, err := os.Create(dstPath)
	if err != nil {
		s.Stop()
		return err
	}
	defer out.Close()

	if _, err := io.Copy(out, resp.Body); err != nil {
		s.Stop()
		return err
	}

	s.Stop()
	color.Green("✓ Downloaded %s", description)
	return nil
}

func fetchLastUpdateDate() (string, error) {
	logrus.Debug("Fetching latest update date from server")
	req, err := http.NewRequest("GET", opentopoBaseURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", defaultUserAgent)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("unexpected HTTP status %d", resp.StatusCode)
	}

	doc, err := goquery.NewDocumentFromReader(resp.Body)
	if err != nil {
		return "", err
	}

	var fullDate string
	doc.Find("tr.country#andorra td").Each(func(i int, s *goquery.Selection) {
		if i == 4 {
			fullDate = strings.TrimSpace(s.Text())
		}
	})

	if fullDate == "" {
		return "", errors.New("cannot parse update date from HTML")
	}

	parts := strings.Split(fullDate, " ")
	if len(parts) < 1 {
		return "", fmt.Errorf("invalid date format: %q", fullDate)
	}

	date := parts[0]
	logrus.Debugf("Server update date: %s", date)
	return date, nil
}

func lastDownloadPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, ".otm-dl")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return filepath.Join(dir, "last-download.txt"), nil
}

func writeLastDownloadDate(date string) error {
	path, err := lastDownloadPath()
	if err != nil {
		return err
	}
	logrus.Debugf("Recording update date: %s", date)
	return os.WriteFile(path, []byte(date+"\n"), 0o644)
}

func readLastDownloadDate() (string, error) {
	path, err := lastDownloadPath()
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(b)), nil
}
