package scaffold

// apiMCPCatalogueGo emits internal/mcp/catalogue.go.
//
// What an operator sees when deciding what an agent may do. tools/list answers
// the agent's question, "what may I use"; this answers the administrator's,
// "what could I grant", which is a different list because it includes the
// tools this key does not have and the writes this server has turned off.
//
// The two are generated from the same slice, so a tool cannot appear in the
// permission screen and then not exist, which is the usual failure of a
// hand-maintained permission list.
func apiMCPCatalogueGo() string {
	return `package mcp

import (
	"net/http"
	"sort"
	"strings"

	"github.com/gin-gonic/gin"
)

// catalogueTool is one tickable line in the permission screen.
type catalogueTool struct {
	Name        string ` + backtick(`json:"name"`) + `
	Description string ` + backtick(`json:"description"`) + `

	// Writes marks a tool that changes something, for the badge beside it. An
	// operator skimming thirty lines needs to see which ones can do damage
	// without reading thirty descriptions.
	Writes bool ` + backtick(`json:"writes"`) + `

	// Endpoint is what granting this tool means, written exactly as an API
	// key's allowlist wants it: "GET /api/v1/students/:id". The screen sends
	// back the ones that were ticked and they become the key's endpoints.
	//
	// Empty for a tool that reaches no route. Those cannot be withheld and
	// are not shown as choices.
	Endpoint string ` + backtick(`json:"endpoint,omitempty"`) + `
}

type catalogueGroup struct {
	// Resource is the registry name, or empty for the tools that belong to no
	// resource.
	Resource string          ` + backtick(`json:"resource"`) + `
	Label    string          ` + backtick(`json:"label"`) + `
	Tools    []catalogueTool ` + backtick(`json:"tools"`) + `
}

type catalogue struct {
	// App is this installation's name, for the screen to put in the prompt it
	// hands somebody to paste into their agent. An agent told it is connected
	// to "the API" will write about the API; told it is connected to
	// Northwind, it will write about Northwind.
	App string ` + backtick(`json:"app"`) + `

	// Instructions is what an operator has written for connected agents, as
	// the server would send it on connect. Shown on the screen so the prompt
	// and the handshake cannot say different things.
	Instructions string ` + backtick(`json:"instructions,omitempty"`) + `

	// Endpoint is where an agent connects.
	Endpoint string ` + backtick(`json:"endpoint"`) + `

	// AlwaysEndpoints are added to every agent key without being ticked.
	//
	// The MCP endpoint itself, because a key that cannot reach it has every
	// tool and no way to call one. And /auth/me, because whoami is offered to
	// every agent and dispatches there: without the grant it is refused, and
	// the first thing a connecting agent reports is that it cannot tell you
	// whose permissions it is working under. It reveals nothing the key
	// holder does not already have - it is their own account.
	AlwaysEndpoints []string ` + backtick(`json:"always_endpoints"`) + `

	// RequiredEndpoint has to be in every agent key's allowlist, or the key
	// cannot reach the MCP endpoint at all and every tool it was granted is
	// unreachable. The screen adds it without asking; it is listed here so
	// that anything building a key by hand knows.
	RequiredEndpoint string ` + backtick(`json:"required_endpoint"`) + `

	// WritesEnabled is the server's own switch. With it off, the write tools
	// are still listed, so an operator can see what exists and why it is
	// unavailable, and still refused if granted.
	WritesEnabled bool ` + backtick(`json:"writes_enabled"`) + `

	Groups []catalogueGroup ` + backtick(`json:"groups"`) + `
}

// alwaysGranted is what every agent key carries whether or not anybody ticks
// it: the endpoint the agent speaks through, and the one whoami reads.
//
// Written here rather than in the screen so that anything building a key by
// hand, or a second screen later, cannot forget half of it.
func alwaysGranted(base string) []string {
	return []string{
		"POST " + base,
		"GET /api/" + apiVersion + "/auth/me",
	}
}

// Catalogue serves the permission screen. Mount it where only an operator can
// reach it: it describes every tool in the system, including the ones this
// caller could not use.
func (s *Server) Catalogue(c *gin.Context) {
	base := "/api/" + apiVersion + "/mcp"
	out := catalogue{
		AlwaysEndpoints:  alwaysGranted(base),
		App:              s.name,
		Instructions:     s.instructionsFor(c),
		Endpoint:         base,
		RequiredEndpoint: "POST " + base,
		WritesEnabled:    s.writes,
	}

	byResource := map[string][]catalogueTool{}
	for _, entry := range s.allTools() {
		line := catalogueTool{
			Name:        entry.Name,
			Description: entry.Description,
			Writes:      entry.Writes,
		}
		if entry.Pattern != "" {
			line.Endpoint = strings.ToUpper(entry.Method) + " " + entry.Pattern
		}
		byResource[entry.Resource] = append(byResource[entry.Resource], line)
	}

	names := make([]string, 0, len(byResource))
	for name := range byResource {
		if name != "" {
			names = append(names, name)
		}
	}
	sort.Strings(names)

	// The tools that belong to no resource go first, because they are the ones
	// an operator wants on almost every key and should not have to scroll past
	// forty resources to find.
	if meta, ok := byResource[""]; ok {
		out.Groups = append(out.Groups, catalogueGroup{
			Label: "This application",
			Tools: sortedTools(meta),
		})
	}
	for _, name := range names {
		out.Groups = append(out.Groups, catalogueGroup{
			Resource: name,
			Label:    humanLabel(name),
			Tools:    sortedTools(byResource[name]),
		})
	}

	c.JSON(http.StatusOK, gin.H{"data": out})
}

func sortedTools(tools []catalogueTool) []catalogueTool {
	// Reads first, then writes, each alphabetically. An operator ticking a
	// read-only key reads down the list and stops where the badges start.
	sort.SliceStable(tools, func(i, j int) bool {
		if tools[i].Writes != tools[j].Writes {
			return !tools[i].Writes
		}
		return tools[i].Name < tools[j].Name
	})
	return tools
}

// humanLabel turns blog_posts into "Blog posts", for a heading.
func humanLabel(name string) string {
	words := strings.Split(name, "_")
	for i, word := range words {
		if i == 0 && word != "" {
			words[i] = strings.ToUpper(word[:1]) + word[1:]
		}
	}
	return strings.Join(words, " ")
}
`
}
