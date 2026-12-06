package arr

// MaxLimit is the largest page size an agent can ask for.
const MaxLimit = 100

// Page is a paginated list returned to the agent.
type Page[T any] struct {
	Total      int `json:"total"`
	Offset     int `json:"offset"`
	NextOffset int `json:"next_offset,omitempty"`
	Items      []T `json:"items"`
}

// Paginate returns a page of items. limit is clamped to [1, MaxLimit].
func Paginate[T any](items []T, offset, limit int) Page[T] {
	limit = min(max(limit, 1), MaxLimit)
	offset = max(offset, 0)
	page := Page[T]{Total: len(items), Offset: offset, Items: []T{}}
	if offset >= len(items) {
		return page
	}
	end := min(offset+limit, len(items))
	page.Items = items[offset:end]
	if end < len(items) {
		page.NextOffset = end
	}
	return page
}

// GB converts bytes to gigabytes with two decimals.
func GB(bytes int64) float64 {
	return float64(bytes*100/(1<<30)) / 100
}

// Truncate shortens long text, such as overviews, to n characters.
func Truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
