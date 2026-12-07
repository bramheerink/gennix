package ui

import (
	"os"
	"strings"
)

// Every category and store group gets an emoji. Only emoji that are drawn as
// a colour picture by default (Emoji_Presentation) are used: they are two
// columns wide in every terminal. Emoji that need an invisible variation
// selector (⚙️, ❄️) are measured differently by different terminals and would
// shift the frames (TestIcons guards this). The Linux text console cannot
// draw emoji, so they are off there, and GENNIX_NO_EMOJI=1 turns them off.
var icons = map[string]string{
	// option categories (My machine, browse all)
	"System & Boot":               "🚀",
	"Hardware":                    "🔌",
	"Networking":                  "🌐",
	"Network Services":            "📡",
	"Desktop & Graphics":          "💻",
	"Sound & Media":               "🔊",
	"Language, Time & Keyboard":   "🌍",
	"Users & Security":            "🔐",
	"Program settings":            "🧰",
	"Environment & Shell":         "🐚",
	"Virtualization & Containers": "🐳",
	"Nix & Package Management":    "🧊",
	"File Sharing":                "📂",
	"Backup":                      "💾",
	"Web Servers":                 "🏭",
	"Web Applications":            "🧩",
	"Databases":                   "🐘",
	"Monitoring & Logging":        "📈",
	"Mail":                        "📧",
	"Chat & Communication":        "💬",
	"Development":                 "🔧",
	"Servers & Clusters":          "🏢",
	"Home Automation":             "🏠",
	"Games":                       "🎮",
	"Other":                       "🔹",
	"Your Modules":                "🧩",
	"Your Programs":               "🧰",
	"Your Services":               "📡",
	"Home & Files":                "🏠",
	"Look & Desktop":              "🎨",
	"Other (Home)":                "🔹",
	"Server software":             "🔩",
	// software store groups
	"Software":            "📦",
	"Installed":           "✅",
	"Desktop essentials":  "⭐",
	"Home server":         "🏡",
	"Internet & Browsers": "🌐",
	"Office & Writing":    "📝",
	"Graphics & Photos":   "🎨",
	"Music & Audio":       "🎵",
	"Video":               "🎬",
	"Terminal tools":      "📟",
	"System & Hardware":   "🔌",
	"Security & Privacy":  "🔐",
	"Files & Sync":        "📂",
	"Science & Education": "🔬",
	"Fonts & Themes":      "🔤",
	"Desktop":             "💻",
	"Servers & Services":  "📡",
}

var emojiOn = os.Getenv("GENNIX_NO_EMOJI") == "" && os.Getenv("TERM") != "linux"

// withIcon puts a category's emoji before its name (two columns and a space).
func withIcon(name string) string {
	if !emojiOn {
		return name
	}
	if e := icons[strings.TrimSpace(name)]; e != "" {
		return e + " " + name
	}
	return "   " + name // keep names aligned
}
