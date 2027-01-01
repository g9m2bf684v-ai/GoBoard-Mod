package legacy

import (
	"github.com/gin-gonic/gin"

	"goboard/internal/store/db"
)

func knowledgeMap(k db.Knowledge) gin.H {
	return gin.H{
		"id":         k.ID,
		"language":   k.Language,
		"category":   k.Category,
		"title":      k.Title,
		"body":       k.Body,
		"show":       boolInt(k.Visible),
		"sort":       k.Sort,
		"created_at": k.CreatedAt.Unix(),
		"updated_at": k.UpdatedAt.Unix(),
	}
}

func (h *Handler) knowledgeFetch(c *gin.Context) {
	in, u, ctx := input(c), current(c), c.Request.Context()
	if id, okID := number(in, "id"); okID && id > 0 {
		row, err := h.Knowledge.Read(ctx, u, id)
		if err != nil {
			fail(c, err)
			return
		}
		ok(c, knowledgeMap(row))
		return
	}
	language := text(in, "language")
	if language == "" {
		language = "zh-CN"
	}
	_, rows, err := h.Knowledge.Search(ctx, u, language, text(in, "keyword"))
	if err != nil {
		fail(c, err)
		return
	}
	grouped := make(map[string][]gin.H)
	for _, row := range rows {
		grouped[row.Category] = append(grouped[row.Category], gin.H{
			"id":         row.ID,
			"category":   row.Category,
			"title":      row.Title,
			"updated_at": row.UpdatedAt.Unix(),
		})
	}
	ok(c, grouped)
}

func (h *Handler) knowledgeCategory(c *gin.Context) {
	rows, err := h.Store.ListKnowledge(c.Request.Context())
	if err != nil {
		fail(c, err)
		return
	}
	language := text(input(c), "language")
	seen := make(map[string]bool)
	out := make([]string, 0)
	for _, row := range rows {
		if !row.Visible || (language != "" && row.Language != language) || seen[row.Category] {
			continue
		}
		seen[row.Category] = true
		out = append(out, row.Category)
	}
	ok(c, out)
}
