package planning

import (
	"html/template"
	"net/http"
	"sort"
	"strings"

	"github.com/gin-gonic/gin"

	"personal/action/webui"
	"personal/domain"
	"personal/gateways"
)

// einkNextBlocks is how many pending blocks after the current one the e-ink
// page lists.
const einkNextBlocks = 3

const einkHTMLTemplate = `<!DOCTYPE html>
<html lang="ru">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>Plan</title>
    <style>
        * {
            margin: 0;
            padding: 0;
            box-sizing: border-box;
        }

        body {
            font-family: 'SF Mono', Menlo, Consolas, monospace;
            background: #fff;
            color: #000;
        }

        .dashboard {
            width: 100vw;
            height: 100vh;
            border: 2px solid #000;
            padding: 16px;
            overflow: hidden;
            display: flex;
            flex-direction: column;
            gap: 14px;
        }

        .focus {
            font-size: 26px;
            font-weight: 700;
            line-height: 1.2;
        }

        .ends {
            font-size: 14px;
            margin-top: 4px;
        }

        .expired {
            font-size: 20px;
            font-weight: 700;
            border: 2px solid #000;
            padding: 8px 10px;
        }

        .current {
            border: 3px solid #000;
            border-radius: 8px;
            padding: 12px 14px;
        }

        .current-title {
            font-size: 34px;
            font-weight: 700;
            line-height: 1.15;
        }

        .meta {
            font-size: 15px;
            margin-top: 6px;
        }

        .next-title {
            font-size: 11px;
            font-weight: 600;
            letter-spacing: 0.5px;
            text-transform: uppercase;
            margin-bottom: 6px;
        }

        .next li {
            list-style: none;
            font-size: 17px;
            padding: 3px 0;
            border-bottom: 1px solid #000;
        }

        .footer {
            margin-top: auto;
            font-size: 15px;
            display: flex;
            gap: 24px;
        }
    </style>
</head>
<body>
    <div class="dashboard">
{{if .NoPlan}}        <div class="focus">Плана нет</div>
{{else}}{{if .ExpiredLabel}}        <div class="expired">{{.ExpiredLabel}}</div>
{{end}}        <div>
            <div class="focus">{{.Focus}}</div>
            {{if not .ExpiredLabel}}<div class="ends">до {{.EndsAt}}</div>{{end}}
        </div>
{{with .Current}}        <div class="current">
            <div class="current-title">{{.Title}}</div>
            <div class="meta">{{.Meta}}</div>
            {{if or .Type .Slot}}<div class="meta">{{if .Type}}Тип: {{.Type}}{{if .Slot}} · {{end}}{{end}}{{.Slot}}</div>{{end}}
        </div>
{{else}}{{if .AllDone}}        <div class="current"><div class="current-title">Все блоки сделаны</div></div>
{{end}}{{end}}{{if .Next}}        <div class="next">
            <div class="next-title">{{.NextTitle}}</div>
            <ul>
{{range .Next}}{{if .PlanEnd}}                <li><strong>Конец плана {{.PlanEnd}}</strong></li>
{{end}}                <li>{{if .Slot}}{{.Slot}} · {{end}}{{.Title}} · {{.Priority}}</li>
{{end}}            </ul>
        </div>
{{end}}        <div class="footer">
{{range .Remaining}}            <span>{{.}}</span>
{{end}}        </div>
{{end}}    </div>
</body>
</html>`

var einkTemplate = template.Must(template.New("planEink").Parse(einkHTMLTemplate))

type einkBlock struct {
	Title    string
	Meta     string
	Slot     string
	Type     string // the current block's type
	Priority string
	// PlanEnd, on the first next block past the plan's end, is the
	// «Конец плана» line before it.
	PlanEnd string
}

type einkData struct {
	NoPlan       bool
	Focus        string
	EndsAt       string
	ExpiredLabel string
	Current      *einkBlock
	AllDone      bool
	NextTitle    string
	Next         []einkBlock
	Remaining    []string
}

// EinkWebHandler renders GET /web/plan/eink: a fixed-viewport, black-and-white
// screenshot page for the e-ink display with the focus, the current block,
// the next pending blocks and the vital and important blocks left. Like
// GET /web/achievements/eink it is opened by a screen key, no login.
func EinkWebHandler(c *gin.Context) {
	ctx := c.Request.Context()
	db := gateways.DBFromContext(ctx)
	if db == nil {
		c.String(http.StatusInternalServerError, "Database not available")
		return
	}
	at := now()

	loc, err := location()
	if err != nil {
		c.String(http.StatusInternalServerError, "Failed to load timezone: %v", err)
		return
	}

	plan, err := shownPlan(ctx, db, webui.CurrentUserID(c), at)
	if err != nil {
		c.String(http.StatusInternalServerError, "Failed to load plan: %v", err)
		return
	}

	data := einkData{NoPlan: plan == nil}
	if plan != nil {
		data.Focus = plan.Focus
		data.EndsAt = dayLabel(plan.EndsAt, loc)
		for _, p := range []domain.PlanBlockPriority{domain.PlanBlockPriorityVital, domain.PlanBlockPriorityImportant} {
			if label := remainingLabel(plan, p); label != "" {
				data.Remaining = append(data.Remaining, label)
			}
		}

		if expired(plan, at) {
			data.ExpiredLabel = "План истёк " + dayLabel(plan.EndsAt, loc) + " — подведи итоги и запланируй"
			data.NextTitle = "Не сделано"
			for _, b := range plan.Blocks {
				if !b.Done() && b.Priority != domain.PlanBlockPriorityOptional {
					data.Next = append(data.Next, einkBlock{Title: b.Title, Priority: string(b.Priority)})
				}
			}
		} else {
			current := CurrentBlock(plan, at)
			data.AllDone = current == nil
			if current != nil {
				data.Current = &einkBlock{Title: current.Title, Meta: blockMeta(*current), Slot: slotLabel(*current, loc)}
				if current.TypeName != nil {
					data.Current.Type = *current.TypeName
				}
				data.NextTitle = "Дальше"
				var next []domain.PlanBlock
				for _, b := range plan.Blocks {
					if !b.Done() && !b.Missed && b.ID != current.ID && b.StartsAt != nil {
						next = append(next, b)
					}
				}
				sort.SliceStable(next, func(i, j int) bool { return next[i].StartsAt.Before(*next[j].StartsAt) })
				endShown := PastEnd(plan, *current)
				for _, b := range next {
					if len(data.Next) == einkNextBlocks {
						break
					}
					item := einkBlock{Title: b.Title, Slot: slotLabel(b, loc), Priority: string(b.Priority)}
					if !endShown && PastEnd(plan, b) {
						item.PlanEnd = planEndLabel(plan, loc)
						endShown = true
					}
					data.Next = append(data.Next, item)
				}
			}
		}
	}

	var buf strings.Builder
	if err := einkTemplate.Execute(&buf, data); err != nil {
		c.String(http.StatusInternalServerError, "Render error: %v", err)
		return
	}

	c.Header("Content-Type", "text/html; charset=utf-8")
	c.String(http.StatusOK, buf.String())
}
