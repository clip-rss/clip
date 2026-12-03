package runtime

import (
	"fmt"
	"strings"
)

const nativeUIStateKey = "native_ui_v1"

// UIState owns only resettable interface state. Reading and theme preferences
// continue to come from the existing application settings row.
type UIState struct {
	WindowWidth         int            `json:"windowWidth,omitempty"`
	WindowHeight        int            `json:"windowHeight,omitempty"`
	SidebarWidth        int            `json:"sidebarWidth"`
	ListWidth           int            `json:"listWidth"`
	SidebarCollapsed    bool           `json:"sidebarCollapsed"`
	SearchHistory       []string       `json:"searchHistory"`
	CollapsedCategories map[int64]bool `json:"collapsedCategories,omitempty"`
	FeedSort            string         `json:"feedSort,omitempty"`
}

// WindowSize initializes only native interface state. Legacy settings and
// resettable WebView state remain untouched during the migration.
func (state UIState) WindowSize() (int, int) {
	if state.WindowWidth == 0 || state.WindowHeight == 0 {
		return 1200, 800
	}
	return max(800, state.WindowWidth), max(600, state.WindowHeight)
}

func (s *Services) LoadUIState() (UIState, error) {
	state := UIState{SidebarWidth: 260, ListWidth: 380, SearchHistory: []string{}}
	_, err := s.Store.GetJSONSetting(nativeUIStateKey, &state)
	if err != nil {
		return UIState{}, err
	}
	if state.SidebarWidth < 1 || state.ListWidth < 1 {
		return UIState{}, fmt.Errorf("invalid saved native column widths")
	}
	return state, nil
}

func (s *Services) SaveUIState(state UIState) error {
	if state.SidebarWidth < 1 || state.ListWidth < 1 {
		return fmt.Errorf("native column widths must be positive")
	}
	state.SearchHistory = normalizeHistory(state.SearchHistory)
	return s.Store.SetJSONSetting(nativeUIStateKey, state)
}

func normalizeHistory(history []string) []string {
	result := []string{}
	seen := map[string]bool{}
	for _, term := range history {
		term = strings.TrimSpace(term)
		if term == "" || seen[term] {
			continue
		}
		seen[term] = true
		result = append(result, term)
		if len(result) == 5 {
			break
		}
	}
	return result
}

func (s *Services) RememberSearch(term string) error {
	state, err := s.LoadUIState()
	if err != nil {
		return err
	}
	state.SearchHistory = append([]string{term}, state.SearchHistory...)
	return s.SaveUIState(state)
}
