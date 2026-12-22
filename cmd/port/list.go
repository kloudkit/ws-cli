package port

import (
	"cmp"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/kloudkit/ws-cli/cmd/cli"
	"github.com/kloudkit/ws-cli/internals/port"
	"github.com/kloudkit/ws-cli/internals/styles"
)

const unknown = "unknown"

var visibilityStyles = map[string]lipgloss.Style{"public": styles.Success, "private": styles.Muted, unknown: styles.Warning}

type survey struct {
	listeners []port.Listener
	listing   port.Listing
	listErr   error
	tab       []port.TabPort
	tabErr    error
}

type entry struct {
	Port       int      `json:"port"`
	Listening  bool     `json:"listening"`
	Addresses  []string `json:"addresses"`
	Visibility string   `json:"visibility"`
	SharedBy   string   `json:"sharedBy,omitzero"`
	URLs       []string `json:"urls"`
	Tab        string   `json:"tab"`
}

func (e entry) cells() []string {
	visibility := styles.Dot(visibilityStyles[e.Visibility], e.Visibility)
	if e.SharedBy != "" {
		visibility += " (" + e.SharedBy + ")"
	}

	addresses := strings.Join(e.Addresses, " ")

	return []string{strconv.Itoa(e.Port), cmp.Or(addresses, "not listening"), visibility, strings.Join(e.URLs, " "), cmp.Or(e.Tab, "-")}
}

func (s survey) entries() []entry {
	editors, found := map[int]bool{}, map[int]*entry{}

	at := func(number int) *entry {
		if editors[number] {
			return &entry{}
		}

		if found[number] == nil {
			found[number] = &entry{Port: number, Visibility: "private"}
			if s.listErr != nil {
				found[number].Visibility = unknown
			}
			if s.tabErr != nil {
				found[number].Tab = unknown
			}
		}

		return found[number]
	}

	for _, listener := range s.listeners {
		if editors[listener.Port] = listener.Editor; !listener.Editor {
			e := at(listener.Port)
			e.Listening, e.Addresses = true, listener.Addresses
		}
	}

	for _, share := range s.listing.Shares {
		e := at(share.Port)
		e.Visibility, e.SharedBy, e.URLs = share.Access, share.Source.String(), share.URLs
	}

	for _, tab := range s.tab {
		if tab.Forwarded || found[tab.Port] != nil {
			at(tab.Port).Tab = tabState(tab)
		}
	}

	entries := make([]entry, 0, len(found))
	for _, e := range found {
		entries = append(entries, *e)
	}

	slices.SortFunc(entries, func(a, b entry) int { return a.Port - b.Port })

	return entries
}

func tabState(tab port.TabPort) string {
	state := "detected"
	if tab.Forwarded {
		state = "forwarded, " + tab.Privacy
	}

	if tab.Running != nil && !*tab.Running {
		state += ", unused"
	}

	return state
}

func (s survey) result() cli.Result {
	entries := s.entries()

	result := cli.Result{Data: entries, Text: func(out io.Writer) {
		table := styles.NewTable("Port", "Address", "Visibility", "URL", "Ports View").Title("Ports")
		for _, e := range entries {
			table.Rows(e.cells())
		}
		table.Print(out)

		if s.listErr == nil && !s.listing.Enabled {
			fmt.Fprintln(out)
			styles.PrintMuted(out, "Public ports are off. Set WS_SERVER_PROXY_ALLOW_PUBLIC to allow them")
		}
	}}

	switch {
	case s.listErr != nil:
		result.Warnings = append(result.Warnings, "Cannot read the public ports: "+s.listErr.Error())
	case s.listing.Enabled && !s.listing.LoginRequired:
		result.Warnings = append(result.Warnings, openNotice)
	}

	if s.tabErr != nil {
		result.Warnings = append(result.Warnings, "Cannot read the Ports view: "+s.tabErr.Error())
	}

	return result
}

func listening(*cli.Context) []string {
	listeners, _ := port.Listeners()

	var ports []string
	for _, listener := range listeners {
		if !listener.Editor {
			ports = append(ports, strconv.Itoa(listener.Port))
		}
	}

	return ports
}

func shared(*cli.Context) []string {
	listing, _ := port.List()

	ports := make([]string, len(listing.Shares))
	for i, share := range listing.Shares {
		ports[i] = fmt.Sprintf("%d\t%s", share.Port, share.Source)
	}

	return ports
}
