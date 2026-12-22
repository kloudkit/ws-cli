package prompt

import (
	"errors"
	"os"
	"strings"

	"charm.land/huh/v2"
	lipgloss "charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/kloudkit/ws-cli/internals/styles"
	"github.com/kloudkit/ws-cli/internals/terminal"
)

var ErrAborted = errors.New("cancelled")

const visibleChoices = 12

var (
	Allowed     = func() bool { return terminal.Is(os.Stdin) && terminal.Is(os.Stderr) }
	Choose      = choose
	Confirm     = confirm
	NewPassword = newPassword
)

func ask(fields ...huh.Field) error {
	accessible := os.Getenv("TERM") == "dumb" || os.Getenv("ACCESSIBLE") != ""

	groups := make([]*huh.Group, len(fields))
	for i, field := range fields {
		groups[i] = huh.NewGroup(field)
	}

	form := huh.NewForm(groups...).
		WithInput(os.Stdin).
		WithOutput(os.Stderr).
		WithTheme(huh.ThemeFunc(theme)).
		WithAccessible(accessible)

	err := form.Run()
	if errors.Is(err, huh.ErrUserAborted) || err == nil && !accessible && form.State != huh.StateCompleted {
		return ErrAborted
	}

	return err
}

func choose(title string, choices []string) (string, error) {
	width := 0
	for _, choice := range choices {
		value, _, _ := strings.Cut(choice, "\t")
		width = max(width, len(value))
	}

	room := terminal.Width() - 8

	options := make([]huh.Option[string], len(choices))
	for i, choice := range choices {
		value, description, _ := strings.Cut(choice, "\t")
		label := strings.TrimSpace(value + strings.Repeat(" ", width-len(value)+2) + description)
		if room > 0 {
			label = ansi.Truncate(label, room, "…")
		}

		options[i] = huh.NewOption(label, value)
	}

	var picked string
	field := huh.NewSelect[string]().Title(title).Options(options...).Value(&picked)
	if len(choices) > visibleChoices {
		field.Description("Type / to filter").Height(visibleChoices + 2)
	}

	return picked, ask(field)
}

func confirm(question string) (bool, error) {
	var agreed bool

	err := ask(huh.NewConfirm().Title(question).Affirmative("Yes").Negative("No").Value(&agreed))

	return agreed && err == nil, err
}

func newPassword() (string, error) {
	var password, repeated string

	required := func(value string) error {
		if strings.TrimSpace(value) == "" {
			return errors.New("enter a password")
		}

		return nil
	}

	same := func(value string) error {
		if value != password {
			return errors.New("the passwords differ")
		}

		return nil
	}

	err := ask(
		huh.NewInput().Title("Password").EchoMode(huh.EchoModePassword).Validate(required).Value(&password),
		huh.NewInput().Title("Repeat the password").EchoMode(huh.EchoModePassword).Validate(same).Value(&repeated),
	)

	return password, err
}

func theme(dark bool) *huh.Styles {
	t := huh.ThemeBase(dark)

	paint := func(f *huh.FieldStyles) {
		f.Base = f.Base.BorderForeground(styles.Surface2)
		f.Title = styles.Header
		f.Description = styles.Muted
		f.ErrorIndicator = f.ErrorIndicator.Foreground(styles.Red)
		f.ErrorMessage = f.ErrorMessage.Foreground(styles.Red)
		f.SelectSelector = lipgloss.NewStyle().Foreground(styles.Mauve).SetString("❯ ")
		f.Option = styles.Value
		f.FocusedButton = f.FocusedButton.Foreground(styles.Base).Background(styles.Mauve)
		f.BlurredButton = f.BlurredButton.Foreground(styles.Text).Background(styles.Surface0)
		f.TextInput.Prompt = lipgloss.NewStyle().Foreground(styles.Teal)
		f.TextInput.Cursor = lipgloss.NewStyle().Foreground(styles.Mauve)
	}

	paint(&t.Focused)
	paint(&t.Blurred)

	return t
}
