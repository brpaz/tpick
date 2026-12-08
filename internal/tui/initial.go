package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/brpaz/tpick/internal/session"
)

// startInitial performs the run requested on the command line, if any. When it
// cannot, the picker stays open and says why.
func (m *model) startInitial() tea.Cmd {
	var plan session.Plan
	var err error
	switch {
	case m.opts.Last:
		plan, err = session.Last(m.root, m.opts.History, m.adapters)
	case m.opts.File != "":
		found := make([]session.Found, len(m.list.Items()))
		for i, li := range m.list.Items() {
			it := li.(item)
			found[i] = session.Found{Test: it.test, Adapter: it.adapter}
		}
		plan, err = session.File(m.root, found, m.opts.File, m.opts.Line)
	default:
		return nil
	}
	if err != nil {
		return m.list.NewStatusMessage(err.Error())
	}
	return m.start(plan.Label, plan.Targets)
}
