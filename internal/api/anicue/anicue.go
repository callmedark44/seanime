package anicue

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	defaultBaseURL = "https://www.anicue.app"
	userAgent      = "Seanime/3.0"
)

var (
	ErrNoUpcomingChapter = errors.New("anicue: no upcoming chapter")

	nextAiringAtRegex      = regexp.MustCompile(`"next_airing_at":"([^"]+)"`)
	nextAiringEpisodeRegex = regexp.MustCompile(`"next_airing_episode":(\d+)`)
	releaseBlockRegex      = regexp.MustCompile(`\{[^{}]*"chapter_number":(\d+)[^{}]*\}`)
	flatBlockRegex         = regexp.MustCompile(`\{[^{}]*\}`)
	chapterNumberRegex     = regexp.MustCompile(`"chapter_number":(\d+)`)
	releasedAtRegex        = regexp.MustCompile(`"released_at":"([^"]+)"`)
	scheduledAtRegex       = regexp.MustCompile(`"scheduled_at":"([^"]+)"`)
)

type (
	Client struct {
		httpClient *http.Client
		baseURL    string
	}

	UpcomingChapter struct {
		MediaId       int   `json:"mediaId"`
		ChapterNumber int   `json:"chapterNumber"`
		AirAt         int64 `json:"airAt"`
		IsEstimate    bool  `json:"isEstimate"`
	}
)

func NewClient() *Client {
	return &Client{
		httpClient: &http.Client{Timeout: 15 * time.Second},
		baseURL:    defaultBaseURL,
	}
}

func (c *Client) GetUpcomingChapter(ctx context.Context, mediaID int) (*UpcomingChapter, error) {
	body, err := c.fetchPage(ctx, mediaID)
	if err != nil {
		return nil, err
	}
	return ParseUpcomingChapter(mediaID, body)
}

// FetchChapters returns the upcoming chapter (when tracked) and the released
// chapter history from a single page fetch.
func (c *Client) FetchChapters(ctx context.Context, mediaID int) (*UpcomingChapter, []*UpcomingChapter, error) {
	body, err := c.fetchPage(ctx, mediaID)
	if err != nil {
		return nil, nil, err
	}
	upcoming, upErr := ParseUpcomingChapter(mediaID, body)
	if upErr != nil && !errors.Is(upErr, ErrNoUpcomingChapter) {
		return nil, nil, upErr
	}
	return upcoming, ParseChapterHistory(mediaID, body), nil
}

func (c *Client) fetchPage(ctx context.Context, mediaID int) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/manga/%d/x", c.baseURL, mediaID), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("anicue: %s", resp.Status)
	}

	return io.ReadAll(io.LimitReader(resp.Body, 2<<20))
}

// ParseChapterHistory extracts past chapter releases ("released_at", falling
// back to "scheduled_at") from flat chapter objects embedded in the page.
// Predicted (future estimate) blocks are skipped.
func ParseChapterHistory(mediaID int, body []byte) []*UpcomingChapter {
	page := strings.ReplaceAll(string(body), `\"`, `"`)
	seen := make(map[int]bool)
	history := make([]*UpcomingChapter, 0)
	for _, block := range flatBlockRegex.FindAllString(page, -1) {
		numMatch := chapterNumberRegex.FindStringSubmatch(block)
		if numMatch == nil || strings.Contains(block, `"is_prediction":true`) {
			continue
		}
		num, err := strconv.Atoi(numMatch[1])
		if err != nil || num <= 0 || seen[num] {
			continue
		}
		dateMatch := releasedAtRegex.FindStringSubmatch(block)
		if dateMatch == nil {
			dateMatch = scheduledAtRegex.FindStringSubmatch(block)
		}
		if dateMatch == nil {
			continue
		}
		at, err := parseTime(dateMatch[1])
		if err != nil {
			continue
		}
		seen[num] = true
		history = append(history, &UpcomingChapter{
			MediaId:       mediaID,
			ChapterNumber: num,
			AirAt:         at.Unix(),
			IsEstimate:    false,
		})
	}
	return history
}

func ParseUpcomingChapter(mediaID int, body []byte) (*UpcomingChapter, error) {
	page := strings.ReplaceAll(string(body), `\"`, `"`)

	airingAtMatch := nextAiringAtRegex.FindStringSubmatch(page)
	episodeMatch := nextAiringEpisodeRegex.FindStringSubmatch(page)
	if len(airingAtMatch) == 0 || len(episodeMatch) == 0 {
		return nil, ErrNoUpcomingChapter
	}

	airingAt, err := parseTime(airingAtMatch[1])
	if err != nil {
		return nil, err
	}

	chapterNumber, err := strconv.Atoi(episodeMatch[1])
	if err != nil {
		return nil, err
	}

	isEstimate := false
	for _, block := range releaseBlockRegex.FindAllStringSubmatch(page, -1) {
		if block[1] == episodeMatch[1] {
			isEstimate = strings.Contains(block[0], `"is_prediction":true`)
			break
		}
	}

	return &UpcomingChapter{
		MediaId:       mediaID,
		ChapterNumber: chapterNumber,
		AirAt:         airingAt.Unix(),
		IsEstimate:    isEstimate,
	}, nil
}

func parseTime(value string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, value); err == nil {
		return t, nil
	}
	return time.Parse(time.RFC3339Nano, value)
}
