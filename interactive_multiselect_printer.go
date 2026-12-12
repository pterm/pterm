package pterm

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"atomicgo.dev/cursor"
	"atomicgo.dev/keyboard"
	"atomicgo.dev/keyboard/keys"
	"github.com/lithammer/fuzzysearch/fuzzy"

	"github.com/pterm/pterm/internal"
)

var (
	// DefaultInteractiveMultiselect is the default InteractiveMultiselect printer.
	DefaultInteractiveMultiselect = InteractiveMultiselectPrinter{
		TextStyle:              &ThemeDefault.PrimaryStyle,
		DefaultText:            "Please select your options",
		Options:                []string{},
		OptionStyle:            &ThemeDefault.DefaultText,
		DefaultOptions:         []string{},
		MaxHeight:              5,
		Selector:               "❯",
		SelectorStyle:          &ThemeDefault.SecondaryStyle,
		Filter:                 true,
		KeySelect:              keys.Enter,
		KeyConfirm:             keys.Tab,
		Checkmark:              &ThemeDefault.Checkmark,
		FilterInputPlaceholder: "[type to search]",
	}
)

// InteractiveMultiselectPrinter is a printer for interactive multiselect menus.
type InteractiveMultiselectPrinter struct {
	DefaultText            string
	TextStyle              *Style
	Options                []string
	OptionStyle            *Style
	DefaultOptions         []string
	MaxHeight              int
	Selector               string
	SelectorStyle          *Style
	Filter                 bool
	Checkmark              *Checkmark
	OnInterruptFunc        func()
	ShowSelectedOptions    bool
	FilterInputPlaceholder string

	selectedOption        int
	selectedOptions       []int
	text                  string
	fuzzySearchString     string
	fuzzySearchMatches    []int // indexes into Options
	displayedOptions      []int
	displayedOptionsStart int
	displayedOptionsEnd   int

	// KeySelect is the select key. It cannot be keys.Space when Filter is enabled.
	KeySelect keys.KeyCode

	// KeyConfirm is the confirm key. It cannot be keys.Space when Filter is enabled.
	KeyConfirm keys.KeyCode
}

// WithOptions sets the options.
func (p InteractiveMultiselectPrinter) WithOptions(options []string) *InteractiveMultiselectPrinter {
	p.Options = options
	return &p
}

// WithDefaultOptions sets the default options.
func (p InteractiveMultiselectPrinter) WithDefaultOptions(options []string) *InteractiveMultiselectPrinter {
	p.DefaultOptions = options
	return &p
}

// WithDefaultText sets the default text.
func (p InteractiveMultiselectPrinter) WithDefaultText(text string) *InteractiveMultiselectPrinter {
	p.DefaultText = text
	return &p
}

// WithMaxHeight sets the maximum height of the select menu.
func (p InteractiveMultiselectPrinter) WithMaxHeight(maxHeight int) *InteractiveMultiselectPrinter {
	p.MaxHeight = maxHeight
	return &p
}

// WithFilter sets the Filter option
func (p InteractiveMultiselectPrinter) WithFilter(b ...bool) *InteractiveMultiselectPrinter {
	p.Filter = internal.WithBoolean(b)
	return &p
}

// WithKeySelect sets the confirm key
// It cannot be keys.Space when Filter is enabled.
func (p InteractiveMultiselectPrinter) WithKeySelect(keySelect keys.KeyCode) *InteractiveMultiselectPrinter {
	p.KeySelect = keySelect
	return &p
}

// WithKeyConfirm sets the confirm key
// It cannot be keys.Space when Filter is enabled.
func (p InteractiveMultiselectPrinter) WithKeyConfirm(keyConfirm keys.KeyCode) *InteractiveMultiselectPrinter {
	p.KeyConfirm = keyConfirm
	return &p
}

// WithCheckmark sets the checkmark
func (p InteractiveMultiselectPrinter) WithCheckmark(checkmark *Checkmark) *InteractiveMultiselectPrinter {
	p.Checkmark = checkmark
	return &p
}

// WithOnInterruptFunc sets the function to execute on exit of the input reader
func (p InteractiveMultiselectPrinter) WithOnInterruptFunc(exitFunc func()) *InteractiveMultiselectPrinter {
	p.OnInterruptFunc = exitFunc
	return &p
}

// WithShowSelectedOptions shows the selected options at the bottom if the menu
func (p InteractiveMultiselectPrinter) WithShowSelectedOptions(b ...bool) *InteractiveMultiselectPrinter {
	p.ShowSelectedOptions = internal.WithBoolean(b)
	return &p
}

// WithFilterInputPlaceholder sets the filter input placeholder text.
func (p InteractiveMultiselectPrinter) WithFilterInputPlaceholder(text string) *InteractiveMultiselectPrinter {
	p.FilterInputPlaceholder = text
	return &p
}

// Show shows the interactive multiselect menu and returns the selected entry.
func (p *InteractiveMultiselectPrinter) Show(text ...string) ([]string, error) {
	// should be the first defer statement to make sure it is executed last
	// and all the needed cleanup can be done before
	cancel, exit := internal.NewCancelationSignal(p.OnInterruptFunc)
	defer exit()

	if len(text) == 0 || Sprint(text[0]) == "" {
		text = []string{p.DefaultText}
	}

	p.text = p.TextStyle.Sprint(text[0])
	p.fuzzySearchMatches = p.allOptionIndexes()

	if p.MaxHeight == 0 {
		p.MaxHeight = DefaultInteractiveMultiselect.MaxHeight
	}

	maxHeight := min(p.MaxHeight, len(p.fuzzySearchMatches))

	if len(p.Options) == 0 {
		return nil, fmt.Errorf("no options provided")
	}

	p.displayedOptions = append([]int{}, p.fuzzySearchMatches[:maxHeight]...)
	p.displayedOptionsStart = 0
	p.displayedOptionsEnd = maxHeight

	for _, option := range p.DefaultOptions {
		p.selectOption(option)
	}

	area, err := DefaultArea.Start(p.renderSelectMenu())

	defer func() { _ = area.Stop() }()

	if err != nil {
		return nil, fmt.Errorf("could not start area: %w", err)
	}

	if p.Filter && (p.KeyConfirm == keys.Space || p.KeySelect == keys.Space) {
		return nil, fmt.Errorf("if filter/search is active, keys.Space can not be used for KeySelect or KeyConfirm")
	}

	area.Update(p.renderSelectMenu())

	cursor.Hide()

	defer cursor.Show()

	err = keyboard.Listen(func(keyInfo keys.Key) (stop bool, err error) {
		key := keyInfo.Code

		maxHeight = min(p.MaxHeight, len(p.fuzzySearchMatches))

		switch key {
		case p.KeyConfirm:
			if len(p.fuzzySearchMatches) == 0 {
				return false, nil
			}

			area.Update(p.renderFinishedMenu())

			return true, nil

		case p.KeySelect:
			if len(p.fuzzySearchMatches) > 0 {
				// Toggle the highlighted occurrence. fuzzySearchMatches holds
				// indexes into Options, so duplicated option texts stay
				// independent entries.
				p.toggleOption(p.fuzzySearchMatches[p.selectedOption])
			}

			area.Update(p.renderSelectMenu())

		case keys.RuneKey:
			if p.Filter {
				// Fuzzy search for options
				// append to fuzzy search string
				p.fuzzySearchString += keyInfo.String()
				p.selectedOption = 0
				p.displayedOptionsStart = 0
				p.displayedOptionsEnd = maxHeight
				p.displayedOptions = append([]int{}, p.fuzzySearchMatches[:maxHeight]...)
			}

			area.Update(p.renderSelectMenu())

		case keys.Space:
			if p.Filter {
				p.fuzzySearchString += " "
				p.selectedOption = 0
				area.Update(p.renderSelectMenu())
			}

		case keys.Backspace:
			// Remove last character from fuzzy search string
			if p.fuzzySearchString != "" {
				// Handle UTF-8 characters
				p.fuzzySearchString = string([]rune(p.fuzzySearchString)[:len([]rune(p.fuzzySearchString))-1])
			}

			if p.fuzzySearchString == "" {
				p.fuzzySearchMatches = p.allOptionIndexes()
			}

			p.renderSelectMenu()

			maxHeight = min(len(p.fuzzySearchMatches), p.MaxHeight)

			p.selectedOption = 0
			p.displayedOptionsStart = 0
			p.displayedOptionsEnd = maxHeight
			p.displayedOptions = append([]int{}, p.fuzzySearchMatches[p.displayedOptionsStart:p.displayedOptionsEnd]...)

			area.Update(p.renderSelectMenu())

		case keys.Left:
			// Deselect only the options visible under the current filter.
			for _, optionIndex := range p.fuzzySearchMatches {
				if p.isSelected(optionIndex) {
					p.toggleOption(optionIndex)
				}
			}

			area.Update(p.renderSelectMenu())

		case keys.Right:
			// Select only the options visible under the current filter.
			for _, optionIndex := range p.fuzzySearchMatches {
				if !p.isSelected(optionIndex) {
					p.toggleOption(optionIndex)
				}
			}

			// Keep the result in option order instead of selection order.
			slices.Sort(p.selectedOptions)
			area.Update(p.renderSelectMenu())

		case keys.Up, keys.CtrlP:
			if len(p.fuzzySearchMatches) == 0 {
				return false, nil
			}

			if p.selectedOption > 0 {
				p.selectedOption--
				if p.selectedOption < p.displayedOptionsStart {
					p.displayedOptionsStart--

					p.displayedOptionsEnd--
					if p.displayedOptionsStart < 0 {
						p.displayedOptionsStart = 0
						p.displayedOptionsEnd = maxHeight
					}

					p.displayedOptions = append([]int{}, p.fuzzySearchMatches[p.displayedOptionsStart:p.displayedOptionsEnd]...)
				}
			} else {
				p.selectedOption = len(p.fuzzySearchMatches) - 1
				p.displayedOptionsStart = len(p.fuzzySearchMatches) - maxHeight
				p.displayedOptionsEnd = len(p.fuzzySearchMatches)
				p.displayedOptions = append([]int{}, p.fuzzySearchMatches[p.displayedOptionsStart:p.displayedOptionsEnd]...)
			}

			area.Update(p.renderSelectMenu())

		case keys.Down, keys.CtrlN:
			if len(p.fuzzySearchMatches) == 0 {
				return false, nil
			}

			p.displayedOptions = p.fuzzySearchMatches[:maxHeight]
			if p.selectedOption < len(p.fuzzySearchMatches)-1 {
				p.selectedOption++
				if p.selectedOption >= p.displayedOptionsEnd {
					p.displayedOptionsStart++
					p.displayedOptionsEnd++
					p.displayedOptions = append([]int{}, p.fuzzySearchMatches[p.displayedOptionsStart:p.displayedOptionsEnd]...)
				}
			} else {
				p.selectedOption = 0
				p.displayedOptionsStart = 0
				p.displayedOptionsEnd = maxHeight
				p.displayedOptions = append([]int{}, p.fuzzySearchMatches[p.displayedOptionsStart:p.displayedOptionsEnd]...)
			}

			area.Update(p.renderSelectMenu())

		case keys.CtrlC:
			cancel()
			return true, nil
		}

		return false, nil
	})
	if err != nil {
		Error.Println(err)
		return nil, fmt.Errorf("failed to start keyboard listener: %w", err)
	}

	var result []string
	for _, selectedOption := range p.selectedOptions {
		result = append(result, p.Options[selectedOption])
	}

	return result, nil
}

func (p InteractiveMultiselectPrinter) findOptionByText(text string) int {
	for i, option := range p.Options {
		if option == text {
			return i
		}
	}

	return -1
}

// allOptionIndexes returns the indexes of all options, in option order.
func (p *InteractiveMultiselectPrinter) allOptionIndexes() []int {
	indexes := make([]int, len(p.Options))
	for i := range p.Options {
		indexes[i] = i
	}

	return indexes
}

func (p *InteractiveMultiselectPrinter) isSelected(optionIndex int) bool {
	return slices.Contains(p.selectedOptions, optionIndex)
}

// toggleOption selects the option at optionIndex, or deselects it if it is
// already selected. Selection is tracked by index, not by option text, so
// duplicated option texts are independent entries (issue #535).
func (p *InteractiveMultiselectPrinter) toggleOption(optionIndex int) {
	if optionIndex < 0 || optionIndex >= len(p.Options) {
		return
	}

	if p.isSelected(optionIndex) {
		// Remove from selected options
		for i, selectedOption := range p.selectedOptions {
			if selectedOption == optionIndex {
				p.selectedOptions = append(p.selectedOptions[:i], p.selectedOptions[i+1:]...)
				break
			}
		}
	} else {
		// Add to selected options
		p.selectedOptions = append(p.selectedOptions, optionIndex)
	}
}

// selectOption toggles the first option with the given text. It is used for
// DefaultOptions, which are matched by text.
func (p *InteractiveMultiselectPrinter) selectOption(optionText string) {
	idx := p.findOptionByText(optionText)
	if idx < 0 {
		return
	}

	p.toggleOption(idx)
}

func (p *InteractiveMultiselectPrinter) renderSelectMenu() string {
	var content strings.Builder
	if p.Filter {
		content.WriteString(Sprintf("%s %s: %s\n", p.text, p.SelectorStyle.Sprint(p.FilterInputPlaceholder), p.fuzzySearchString))
	} else {
		content.WriteString(Sprintf("%s: %s\n", p.text, p.fuzzySearchString))
	}

	// find options that match fuzzy search string
	rankedResults := fuzzy.RankFindFold(p.fuzzySearchString, p.Options)
	// map rankedResults to fuzzySearchMatches
	p.fuzzySearchMatches = []int{}
	if len(rankedResults) != len(p.Options) {
		sort.Sort(rankedResults)
	}

	for _, result := range rankedResults {
		p.fuzzySearchMatches = append(p.fuzzySearchMatches, result.OriginalIndex)
	}

	for i, optionIndex := range p.fuzzySearchMatches {
		// Only render options in the displayed options range.
		if i < p.displayedOptionsStart || i >= p.displayedOptionsEnd {
			continue
		}

		option := p.Options[optionIndex]

		var checkmark string
		if p.isSelected(optionIndex) {
			checkmark = fmt.Sprintf("[%s]", p.Checkmark.Checked)
		} else {
			checkmark = fmt.Sprintf("[%s]", p.Checkmark.Unchecked)
		}

		if i == p.selectedOption {
			content.WriteString(Sprintf("%s %s %s\n", p.renderSelector(), checkmark, option))
		} else {
			content.WriteString(Sprintf("  %s %s\n", checkmark, option))
		}
	}

	help := fmt.Sprintf("%s: %s | %s: %s | left: %s | right: %s", p.KeySelect, Bold.Sprint("select"), p.KeyConfirm, Bold.Sprint("confirm"), Bold.Sprint("none"), Bold.Sprint("all"))
	if p.Filter {
		help += fmt.Sprintf(" | type to %s", Bold.Sprint("filter"))
	}

	content.WriteString(ThemeDefault.SecondaryStyle.Sprintln(help))

	// Optionally, add selected options to the menu
	if p.ShowSelectedOptions && len(p.selectedOptions) > 0 {
		selected := make([]string, len(p.selectedOptions))
		for i, optIdx := range p.selectedOptions {
			selected[i] = p.Options[optIdx]
		}

		content.WriteString(ThemeDefault.SecondaryStyle.Sprint("Selected: ") + Green(strings.Join(selected, Gray(", "))) + "\n")
	}

	return content.String()
}

func (p InteractiveMultiselectPrinter) renderFinishedMenu() string {
	var content strings.Builder

	content.WriteString(Sprintf("%s: %s\n", p.text, p.fuzzySearchString))

	for _, option := range p.selectedOptions {
		content.WriteString(Sprintf("  %s %s\n", p.renderSelector(), p.Options[option]))
	}

	return content.String()
}

func (p InteractiveMultiselectPrinter) renderSelector() string {
	return p.SelectorStyle.Sprint(p.Selector)
}
