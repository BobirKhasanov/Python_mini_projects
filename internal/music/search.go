// SearchSong searches for a song on SoundCloud using native API with query fallback
func SearchSong(query string) ([]*SongResult, error) {
	// Try original search query first
	results, err := performSCSearch(query)
	if err == nil && len(results) > 0 {
		return results, nil
	}

	// Fallback 1: Clean query (remove special characters like '.' in S.T.A.Y.)
	cleanedQuery := cleanQuery(query)
	if cleanedQuery != query {
		results, err = performSCSearch(cleanedQuery)
		if err == nil && len(results) > 0 {
			return results, nil
		}
	}

	// Fallback 2: If query contains artist and title (e.g. "studiojenna - No Lie x..."),
	// strip known channel/artist prefixes or search title only.
	if strings.Contains(query, "-") {
		parts := strings.SplitN(query, "-", 2)
		if len(parts) == 2 {
			titleOnly := strings.TrimSpace(parts[1])
			results, err = performSCSearch(titleOnly)
			if err == nil && len(results) > 0 {
				return results, nil
			}
		}
	}

	return nil, fmt.Errorf("no soundcloud results found for %q", query)
}

func performSCSearch(query string) ([]*SongResult, error) {
	clientID, err := GetSoundCloudClientID()
	if err != nil {
		return nil, fmt.Errorf("failed to get client id: %w", err)
	}

	searchURL := fmt.Sprintf("https://api-v2.soundcloud.com/search/tracks?q=%s&client_id=%s&limit=5",
		url.QueryEscape(query), clientID)

	client := &http.Client{Timeout: 10 * time.Second}
	req, err := http.NewRequest("GET", searchURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("soundcloud search failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("soundcloud search status: %s", resp.Status)
	}

	var searchResp struct {
		Collection []struct {
			PermalinkURL string `json:"permalink_url"`
			Title        string `json:"title"`
			Duration     int    `json:"duration"`
			User         struct {
				Username string `json:"username"`
			} `json:"user"`
		} `json:"collection"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&searchResp); err != nil {
		return nil, fmt.Errorf("failed to decode search result: %w", err)
	}

	var results []*SongResult
	for _, item := range searchResp.Collection {
		if item.PermalinkURL == "" || item.Title == "" {
			continue
		}

		durSec := item.Duration / 1000
		results = append(results, &SongResult{
			Title:    item.Title,
			Artist:   item.User.Username,
			Duration: FormatDuration(durSec),
			URL:      item.PermalinkURL,
			Source:   "soundcloud",
		})
	}

	return results, nil
}

// cleanQuery removes dots and extra symbols that break SoundCloud keyword matching
func cleanQuery(q string) string {
	q = strings.ReplaceAll(q, ".", " ")
	return strings.Join(strings.Fields(q), " ")
}
