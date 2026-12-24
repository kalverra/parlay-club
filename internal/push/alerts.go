package push

// AlertKind names one category of push message. It travels with the message
// internally and never reaches the phone.
type AlertKind string

// The alert kinds. Empty is reserved for Send test, which always goes through.
const (
	AlertNewSlip    AlertKind = "new_slip"
	AlertReminder   AlertKind = "reminder"
	AlertReady      AlertKind = "ready"
	AlertMyResult   AlertKind = "my_result"
	AlertFriendPick AlertKind = "friend_pick"
	AlertFriendLeg  AlertKind = "friend_leg"
)

// AlertType describes one alert kind as the profile switches and the send
// filter see it. DefaultOn is the choice for anyone who has not set a
// preference.
type AlertType struct {
	Kind      AlertKind
	Label     string
	Help      string
	DefaultOn bool
}

// AlertTypes lists every alert kind in the order the profile switches show.
var AlertTypes = []AlertType{
	{
		Kind:      AlertNewSlip,
		Label:     "New slips",
		Help:      "When a slip opens for your group.",
		DefaultOn: true,
	},
	{
		Kind:      AlertReminder,
		Label:     "Kickoff reminders",
		Help:      "Before kickoff while you still owe picks.",
		DefaultOn: true,
	},
	{
		Kind:      AlertReady,
		Label:     "Ready to place",
		Help:      "When all picks are in, a slip is finalized, or a pick changes after you placed it.",
		DefaultOn: true,
	},
	{
		Kind:      AlertMyResult,
		Label:     "My results",
		Help:      "When your leg settles or a slip you're on is graded.",
		DefaultOn: true,
	},
	{
		Kind:      AlertFriendPick,
		Label:     "Friends' picks",
		Help:      "When a friend adds a pick to a shared slip.",
		DefaultOn: false,
	},
	{
		Kind:      AlertFriendLeg,
		Label:     "Friends' legs",
		Help:      "When a friend's leg settles.",
		DefaultOn: false,
	},
}

// AlertTypeFor returns the alert type for kind, if it is known.
func AlertTypeFor(kind AlertKind) (AlertType, bool) {
	for _, alert := range AlertTypes {
		if alert.Kind == kind {
			return alert, true
		}
	}
	return AlertType{}, false
}

// Enabled reports whether prefs, a user's stored overrides, allow this alert.
// A kind with no stored override uses the default.
func (a AlertType) Enabled(prefs map[string]bool) bool {
	if enabled, ok := prefs[string(a.Kind)]; ok {
		return enabled
	}
	return a.DefaultOn
}
