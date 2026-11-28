// SPEC: _spec/internal/dashboard/review-comments.puml
package dashboard

import (
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
)

// threadsQuery reads a pull request's review threads: where each sits, whether it is resolved or outdated, and
// its comments with their authors.
const threadsQuery = `query($owner: String!, $name: String!, $number: Int!) { repository(owner: $owner, name: $name) {
  pullRequest(number: $number) { ` + threadFields + ` } } }`

// threadFields are a pull request's review threads as parseThreads reads them.
const threadFields = `reviewThreads(first: 100) { nodes { isResolved isOutdated path line startLine originalLine
  originalStartLine comments(first: 20) { nodes { body url author { login __typename ... on User { name } } } } } }`

// prThreads are the review threads of the pull request at prURL as comments, through gh; none when gh cannot answer.
func prThreads(dir, prURL string) []comment {
	owner, name, number, ok := prParts(prURL)
	if !ok || ghPath() != nil {
		return nil
	}
	out, err := ghCommand(dir, "gh", "api", "graphql", "-f", "query="+threadsQuery,
		"-f", "owner="+owner, "-f", "name="+name, "-F", "number="+strconv.Itoa(number))
	if err != nil {
		return nil
	}
	return parseThreads(out)
}

// prParts reads owner, name and number from https://github.com/<owner>/<name>/pull/<number>.
func prParts(prURL string) (owner, name string, number int, ok bool) {
	u, err := url.Parse(prURL)
	if err != nil || u.Host != "github.com" {
		return "", "", 0, false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 4 || parts[2] != "pull" {
		return "", "", 0, false
	}
	n, err := strconv.Atoi(parts[3])
	return parts[0], parts[1], n, err == nil && n > 0
}

func parseThreads(b []byte) []comment {
	var v struct {
		Data struct {
			Repository struct {
				PullRequest struct {
					ReviewThreads struct {
						Nodes []struct {
							IsResolved, IsOutdated                           bool
							Path                                             string
							Line, StartLine, OriginalLine, OriginalStartLine int
							Comments                                         struct {
								Nodes []struct {
									Body, URL string
									Author    struct {
										Login, Name string
										Typename    string `json:"__typename"`
									}
								}
							}
						}
					}
				}
			}
		}
	}
	if json.Unmarshal(b, &v) != nil {
		return nil
	}
	var out []comment
	for _, th := range v.Data.Repository.PullRequest.ReviewThreads.Nodes {
		cs := th.Comments.Nodes
		if len(cs) == 0 || th.Path == "" {
			continue
		}
		line, start := th.Line, th.StartLine
		if line == 0 {
			line, start = th.OriginalLine, th.OriginalStartLine
		}
		c := comment{path: th.Path, line: max(1, line), pos: -1, outdated: th.IsOutdated, resolved: th.IsResolved,
			body: oneLine(cs[0].Body), url: cs[0].URL, author: githubAuthor(cs[0].Author.Login, cs[0].Author.Typename, cs[0].Author.Name)}
		if start > 0 && start < line {
			c.line, c.end = start, line
		}
		for _, r := range cs[1:] {
			c.replies = append(c.replies, reply{author: githubAuthor(r.Author.Login, r.Author.Typename, r.Author.Name), body: oneLine(r.Body)})
		}
		out = append(out, c)
	}
	return out
}

// githubAuthor names a comment's author as a reader knows them: a person's name, else their login; a bot by
// its product, Copilot's reviewer as Copilot.
func githubAuthor(login, typename, name string) string {
	switch {
	case strings.Contains(strings.ToLower(login), "copilot"):
		return "Copilot"
	case typename == "Bot":
		return strings.TrimSuffix(login, "[bot]")
	case strings.TrimSpace(name) != "":
		return strings.TrimSpace(name)
	case login != "":
		return "@" + login
	}
	return "a deleted account"
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }
