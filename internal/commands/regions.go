package commands

// 地区编码字典：与网页资料页同一份数据，内置在 CLI 里。
// 用于 xpc profile regions 查询，以及 profile update 提交前校验地区编码。

import (
	_ "embed"
	"encoding/json"
	"strings"
	"sync"

	"github.com/spf13/cobra"

	"github.com/xinpianchang/xpc-cli/internal/client"
)

//go:embed regions.json
var regionsJSON []byte

type regionNode struct {
	Label    string        `json:"l"`
	Value    string        `json:"v"`
	Children []*regionNode `json:"c,omitempty"`
}

var (
	regionsOnce sync.Once
	regionsTree []*regionNode
)

func loadRegions() []*regionNode {
	regionsOnce.Do(func() { _ = json.Unmarshal(regionsJSON, &regionsTree) })
	return regionsTree
}

// regionMatch 是一条查询结果：从国家到当前层级的完整编码路径。
type regionMatch struct {
	Path  string            `json:"path"`
	Codes map[string]string `json:"codes"`
}

var regionLevels = []string{"locationCountry", "locationProvince", "locationCity", "locationArea"}

func findRegions(kw, code string, limit int) []regionMatch {
	out := []regionMatch{}
	var walk func(nodes []*regionNode, labels, codes []string)
	walk = func(nodes []*regionNode, labels, codes []string) {
		for _, n := range nodes {
			if len(out) >= limit {
				return
			}
			ls := append(append([]string{}, labels...), n.Label)
			cs := append(append([]string{}, codes...), n.Value)
			hit := (kw != "" && strings.Contains(n.Label, kw)) || (code != "" && strings.EqualFold(n.Value, code))
			if hit && len(cs) <= len(regionLevels) {
				m := regionMatch{Path: strings.Join(ls, " / "), Codes: map[string]string{}}
				for i, c := range cs {
					m.Codes[regionLevels[i]] = c
				}
				out = append(out, m)
			}
			if len(n.Children) > 0 {
				walk(n.Children, ls, cs)
			}
		}
	}
	walk(loadRegions(), nil, nil)
	return out
}

// validateRegionBody 校验 profile update 里的地区编码：必须是字典里存在、层级相连的一条路径。
func validateRegionBody(body map[string]interface{}) error {
	vals := make([]string, len(regionLevels))
	hasAny := false
	for i, k := range regionLevels {
		if v, ok := body[k].(string); ok && strings.TrimSpace(v) != "" {
			vals[i] = strings.TrimSpace(v)
			hasAny = true
		}
	}
	if !hasAny {
		return nil
	}
	nodes := loadRegions()
	for i, v := range vals {
		if v == "" {
			// 后面的层级可以不填，但不能跳过中间层级
			for _, rest := range vals[i+1:] {
				if rest != "" {
					return client.Failure("invalid_argument", "地区编码要从国家开始逐级填写，不能跳过 --"+regionLevels[i], client.ExitUsage)
				}
			}
			return nil
		}
		var found *regionNode
		for _, n := range nodes {
			if n.Value == v {
				found = n
				break
			}
		}
		if found == nil {
			return client.Failure("invalid_argument", "--"+regionLevels[i]+" "+v+" 不是有效的地区编码；用 xpc profile regions --kw 地名 查询", client.ExitUsage)
		}
		nodes = found.Children
	}
	return nil
}

func (a *App) regionsCommand() *cobra.Command {
	var kw, code string
	var limit int
	cmd := &cobra.Command{
		Use:   "regions",
		Short: "查询地区编码（profile update 的 --locationCountry/Province/City/Area 用）",
		Example: "xpc profile regions --kw 石家庄\n" +
			"xpc profile regions --code 130000",
		Args: noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			kw, code = strings.TrimSpace(kw), strings.TrimSpace(code)
			if kw == "" && code == "" {
				return client.Failure("invalid_argument", "需要 --kw 地名 或 --code 编码", client.ExitUsage)
			}
			if limit <= 0 || limit > 200 {
				limit = 20
			}
			return a.emit(map[string]interface{}{
				"list": findRegions(kw, code, limit),
				"tip":  "把 codes 里的字段原样传给 xpc profile update，例如 --locationCountry CN --locationProvince 130000 --locationCity 130100",
			})
		},
	}
	cmd.Flags().StringVar(&kw, "kw", "", "地名关键词，如 石家庄、阿尔巴尼亚")
	cmd.Flags().StringVar(&code, "code", "", "按编码反查，如 130000")
	cmd.Flags().IntVar(&limit, "limit", 20, "最多返回条数")
	return cmd
}
