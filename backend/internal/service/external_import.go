package service

import (
	"context"
	"errors"
	"strings"

	"goboard/internal/guard"
	"goboard/internal/httpx"
	"goboard/internal/store/db"
)

const maxExternalImportNodes = 500

// ExternalImportOptions apply to every node in a batch.
type ExternalImportOptions struct {
	GroupIDs      []int64
	PlanIDs       []int64
	NodeGroupID   *int64
	Show          bool
	HealthEnabled bool
}

// ExternalImportResult reports how many nodes were imported and which lines
// failed. The UI can show partial imports without rolling back successful ones.
type ExternalImportResult struct {
	Imported int      `json:"imported"`
	Skipped  int      `json:"skipped"`
	Errors   []string `json:"errors"`
}

// Import parses Clash YAML or newline-separated node links and saves each node.
func (s *ExternalNodes) Import(ctx context.Context, source, content string, opts ExternalImportOptions) (ExternalImportResult, error) {
	content = strings.TrimSpace(content)
	if content == "" {
		return ExternalImportResult{}, httpx.Invalid("导入内容不能为空")
	}
	source = strings.ToLower(strings.TrimSpace(source))
	var inputs []ExternalNodeInput
	var failures []string
	switch source {
	case "", "links", "uri", "uris":
		inputs, failures = parseExternalLinks(content)
	case "clash", "yaml":
		nodes, err := guard.ParseClash([]byte(content))
		if err != nil {
			return ExternalImportResult{}, httpx.Invalid(err.Error())
		}
		for i := range nodes {
			inputs = append(inputs, externalInputFromServer(&nodes[i]))
		}
	default:
		return ExternalImportResult{}, httpx.Invalid("导入格式只能是 clash 或 links")
	}
	if len(inputs) > maxExternalImportNodes {
		return ExternalImportResult{}, httpx.Invalid("单次最多导入 500 个节点")
	}
	if len(inputs) == 0 && len(failures) == 0 {
		return ExternalImportResult{}, httpx.Invalid("没有可导入的节点")
	}
	result := ExternalImportResult{Errors: failures}
	for i := range inputs {
		input := inputs[i]
		// Provider-supplied labels are cosmetic. Keep the import usable instead
		// of rejecting the whole batch for a name longer than the DB column.
		input.Name = truncateRunes(strings.TrimSpace(input.Name), 255)
		input.GroupIDs = append([]int64{}, opts.GroupIDs...)
		input.PlanIDs = append([]int64{}, opts.PlanIDs...)
		input.NodeGroupID = opts.NodeGroupID
		input.Show = opts.Show
		input.HealthEnabled = opts.HealthEnabled
		if _, err := s.Save(ctx, 0, input); err != nil {
			result.Skipped++
			if len(result.Errors) < 100 {
				result.Errors = append(result.Errors, input.Name+": "+httpx.Text(err))
			}
			continue
		}
		result.Imported++
	}
	if result.Imported == 0 && len(result.Errors) == 0 {
		return result, errors.New("没有节点被导入")
	}
	return result, nil
}

func externalInputFromServer(server *db.Server) ExternalNodeInput {
	return ExternalNodeInput{
		Name: server.Name, Protocol: server.Protocol, Host: server.Host, Port: server.Port,
		Config: server.Config, Client: externalClientFromNode(server.Client),
		Show: true, HealthEnabled: true,
	}
}
