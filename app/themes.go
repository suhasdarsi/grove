package main

import "github.com/egoist/mygo/ui"

// Themes: Classic (DESIGN.md's Stone and Graphite), and the three
// directions the owner was shown: Moon haze (cream paper, slate ink, an
// indigo accent), Ink (white and black, one vermilion accent) and Reading
// (a serif for the notes, a book's measure). Each has a light and a dark
// palette, a type scale (theme.go) and a few layout choices the views
// read from look, the theme of this frame.
type themeSpec struct {
	id, name    string
	light, dark *theme
	typ         typeSet
	textFace    string  // the notes' family when Settings leaves it to the theme
	bulletD     float32 // the bullet's diameter
	calmTasks   bool    // a task's state on its box only: DOING keeps the text color, CANCELED goes secondary
	propTable   bool    // page properties as an aligned key/value table between hairlines
	propKeyW    float32
	sideRule    bool // a hairline where the sidebar meets the note
	headerRule  bool // a hairline under the header
	capsLabels  bool // section labels in small capitals, tracked
	narrow      bool // choosing the theme turns on Paper Mono's narrow spaces
	colMax      float32
}

var themeSpecs = []themeSpec{
	{id: "", name: "Classic", light: lightTheme, dark: darkTheme, typ: classicType, bulletD: 6, colMax: 820},
	{id: "moon", name: "Moon haze", light: moonLight, dark: moonDark, typ: moonType, bulletD: 5, calmTasks: true,
		propTable: true, propKeyW: 88, sideRule: true, headerRule: true, capsLabels: true, narrow: true, colMax: 760},
	{id: "ink", name: "Ink", light: inkLight, dark: inkDark, typ: inkType, bulletD: 4, calmTasks: true,
		propTable: true, propKeyW: 96, sideRule: true, headerRule: true, capsLabels: true, narrow: true, colMax: 720},
	{id: "reading", name: "Reading", light: readLight, dark: readDark, typ: readingType, bulletD: 5, calmTasks: true,
		propTable: true, propKeyW: 88, textFace: serifFaces, colMax: 640},
}

// serifFaces is Reading's text family: macOS's own serifs, nothing bundled.
const serifFaces = "New York, Charter, Georgia"

// look is the theme drawn this frame (useType sets it).
var look = themeSpecs[0]

// themeByID is the theme with id, Classic when there is none.
func themeByID(id string) themeSpec {
	for _, t := range themeSpecs {
		if t.id == id {
			return t
		}
	}
	return themeSpecs[0]
}

// The palettes. Words keep AA (4.5) on the surfaces they sit on; bullets,
// guides and rims are marks, lighter on purpose.

var moonLight = &theme{
	tagHues:    hues("#437EC8", "#038F8F", "#3D914E", "#9D7603", "#B66522", "#BE5A54", "#B55988", "#8969BE"),
	background: ui.Hex("#F1ECE2"), surface: ui.Hex("#F9F6F0"), raised: ui.Hex("#FFFDF8"),
	text: ui.Hex("#232836"), text2: ui.Hex("#545A69"), text3: ui.Hex("#8A8577"), sideText: ui.Hex("#232836"),
	accent: ui.Hex("#2F3E9E"), accentText: ui.Hex("#2F3E9E"), link: ui.Hex("#2F3E9E"), linkHover: ui.Hex("#1F2B7A"),
	tag: ui.Hex("#6E520F"), tagBg: ui.Hex("#EDE3CD"),
	textSel: ui.Hex("#2F3E9E").Alpha(0.20), selection: ui.Hex("#2F3E9E").Alpha(0.09), calendarDay: ui.Hex("#2F3E9E").Alpha(0.12),
	hover: ui.Hex("#232836").Alpha(0.05), sideChosen: ui.Hex("#232836").Alpha(0.07),
	divider: ui.Hex("#E2D8C7"), border: ui.Hex("#E2D8C7"), codeBg: ui.Hex("#EFE8DA"), codeRim: ui.Hex("#E2D8C7"),
	taskRim: ui.Hex("#9A9384"), doing: ui.Hex("#B26B00"), done: ui.Hex("#2F3E9E"), canceled: ui.Hex("#B5AA98"),
	canceledText: ui.Hex("#545A69"), highlight: ui.Hex("#F3D98B").Alpha(0.6), shadow: ui.Hex("#232836").Alpha(0.10),
	bullet: ui.Hex("#C3B8A4"), guide: ui.Hex("#E2D8C7"), checkInk: ui.RGB(255, 255, 255),
}

var moonDark = &theme{
	tagHues:    hues("#6AA7F4", "#16BBBC", "#67BB75", "#CA9D33", "#E28D4F", "#EB827B", "#E181B0", "#B191EA"),
	dark:       true,
	background: ui.Hex("#1B1F2A"), surface: ui.Hex("#232836"), raised: ui.Hex("#2B3142"),
	text: ui.Hex("#ECE5D8"), text2: ui.Hex("#B8B1A4"), text3: ui.Hex("#7F7A70"), sideText: ui.Hex("#ECE5D8"),
	accent: ui.Hex("#93A1FF"), accentText: ui.Hex("#A9B4FF"), link: ui.Hex("#93A1FF"), linkHover: ui.Hex("#B3BDFF"),
	tag: ui.Hex("#E0B765"), tagBg: ui.Hex("#3A3426"),
	textSel: ui.Hex("#93A1FF").Alpha(0.30), selection: ui.Hex("#93A1FF").Alpha(0.13), calendarDay: ui.Hex("#93A1FF").Alpha(0.18),
	hover: ui.Hex("#ECE5D8").Alpha(0.06), sideChosen: ui.Hex("#ECE5D8").Alpha(0.07),
	divider: ui.Hex("#343A4B"), border: ui.Hex("#3A4153"), codeBg: ui.Hex("#2B3142"), codeRim: ui.Hex("#3A4153"),
	taskRim: ui.Hex("#8A8578"), doing: ui.Hex("#E0A24A"), done: ui.Hex("#93A1FF"), canceled: ui.Hex("#5E6475"),
	canceledText: ui.Hex("#B8B1A4"), highlight: ui.Hex("#5A4A1E"), shadow: ui.RGBA(0, 0, 0, 0.45),
	bullet: ui.Hex("#525A6D"), guide: ui.Hex("#343A4B"), checkInk: ui.Hex("#1B1F2A"),
}

var inkLight = &theme{
	tagHues:    hues("#3D84DB", "#179696", "#329B4B", "#A57C00", "#C56604", "#CE5954", "#C35890", "#926BCF"),
	background: ui.Hex("#F7F7F5"), surface: ui.Hex("#FFFFFF"), raised: ui.Hex("#FFFFFF"),
	text: ui.Hex("#0D0D0D"), text2: ui.Hex("#575757"), text3: ui.Hex("#8F8F8F"), sideText: ui.Hex("#0D0D0D"),
	accent: ui.Hex("#C22D0F"), accentText: ui.Hex("#C22D0F"), link: ui.Hex("#C22D0F"), linkHover: ui.Hex("#9E230A"),
	tag: ui.Hex("#0D0D0D"), tagBg: ui.Hex("#EFEFEF"),
	textSel: ui.Hex("#C22D0F").Alpha(0.16), selection: ui.Hex("#0D0D0D").Alpha(0.055), calendarDay: ui.Hex("#C22D0F").Alpha(0.12),
	hover: ui.Hex("#000000").Alpha(0.04), sideChosen: ui.Hex("#000000").Alpha(0.06),
	divider: ui.Hex("#E6E6E6"), border: ui.Hex("#E0E0E0"), codeBg: ui.Hex("#F4F4F4"), codeRim: ui.Hex("#E0E0E0"),
	taskRim: ui.Hex("#6E6E6E"), doing: ui.Hex("#C22D0F"), done: ui.Hex("#0D0D0D"), canceled: ui.Hex("#A8A8A8"),
	canceledText: ui.Hex("#575757"), highlight: ui.Hex("#FFE600").Alpha(0.45), shadow: ui.RGBA(0, 0, 0, 0.08),
	bullet: ui.Hex("#9E9E9E"), guide: ui.Hex("#EDEDED"), checkInk: ui.RGB(255, 255, 255),
}

var inkDark = &theme{
	tagHues:    hues("#6AA7F4", "#16BBBC", "#67BB75", "#CA9D33", "#E28D4F", "#EB827B", "#E181B0", "#B191EA"),
	dark:       true,
	background: ui.Hex("#0A0A0A"), surface: ui.Hex("#000000"), raised: ui.Hex("#141414"),
	text: ui.Hex("#F5F5F5"), text2: ui.Hex("#A3A3A3"), text3: ui.Hex("#6B6B6B"), sideText: ui.Hex("#F5F5F5"),
	accent: ui.Hex("#FF6B4A"), accentText: ui.Hex("#FF6B4A"), link: ui.Hex("#FF6B4A"), linkHover: ui.Hex("#FF8F75"),
	tag: ui.Hex("#F5F5F5"), tagBg: ui.Hex("#1C1C1C"),
	textSel: ui.Hex("#FF6B4A").Alpha(0.30), selection: ui.Hex("#FFFFFF").Alpha(0.08), calendarDay: ui.Hex("#FF6B4A").Alpha(0.18),
	hover: ui.Hex("#FFFFFF").Alpha(0.06), sideChosen: ui.Hex("#FFFFFF").Alpha(0.08),
	divider: ui.Hex("#222222"), border: ui.Hex("#2A2A2A"), codeBg: ui.Hex("#141414"), codeRim: ui.Hex("#2A2A2A"),
	taskRim: ui.Hex("#A3A3A3"), doing: ui.Hex("#FF6B4A"), done: ui.Hex("#F5F5F5"), canceled: ui.Hex("#4A4A4A"),
	canceledText: ui.Hex("#A3A3A3"), highlight: ui.Hex("#4D4400"), shadow: ui.RGBA(0, 0, 0, 0.6),
	bullet: ui.Hex("#5C5C5C"), guide: ui.Hex("#1F1F1F"), checkInk: ui.Hex("#000000"),
}

var readLight = &theme{
	tagHues:    hues("#4A81C5", "#0B9191", "#469254", "#A07809", "#B56930", "#BC605A", "#B35F89", "#8A6DBC"),
	background: ui.Hex("#F2EFE9"), surface: ui.Hex("#FBFAF7"), raised: ui.Hex("#FFFFFF"),
	text: ui.Hex("#2A2825"), text2: ui.Hex("#66625B"), text3: ui.Hex("#86817A"), sideText: ui.Hex("#2A2825"),
	accent: ui.Hex("#2F6F62"), accentText: ui.Hex("#2F6F62"), link: ui.Hex("#2F6F62"), linkHover: ui.Hex("#1F5248"),
	tag: ui.Hex("#8A4B2B"), tagBg: ui.Hex("#F1E6DD"),
	textSel: ui.Hex("#2F6F62").Alpha(0.20), selection: ui.Hex("#2F6F62").Alpha(0.09), calendarDay: ui.Hex("#2F6F62").Alpha(0.12),
	hover: ui.Hex("#2A2825").Alpha(0.045), sideChosen: ui.Hex("#2A2825").Alpha(0.07),
	divider: ui.Hex("#E7E2D8"), border: ui.Hex("#E2DDD2"), codeBg: ui.Hex("#F2EFE9"), codeRim: ui.Hex("#E2DDD2"),
	taskRim: ui.Hex("#9A958C"), doing: ui.Hex("#A8641A"), done: ui.Hex("#2F6F62"), canceled: ui.Hex("#B9B2A6"),
	canceledText: ui.Hex("#66625B"), highlight: ui.Hex("#F6E3A1"), shadow: ui.RGBA(0, 0, 0, 0.08),
	bullet: ui.Hex("#DAD4C8"), guide: ui.Hex("#EEE9E0"), checkInk: ui.RGB(255, 255, 255),
}

var readDark = &theme{
	tagHues:    hues("#6AA7F4", "#16BBBC", "#67BB75", "#CA9D33", "#E28D4F", "#EB827B", "#E181B0", "#B191EA"),
	dark:       true,
	background: ui.Hex("#151513"), surface: ui.Hex("#1C1B19"), raised: ui.Hex("#262522"),
	text: ui.Hex("#E9E5DD"), text2: ui.Hex("#A9A39A"), text3: ui.Hex("#77726A"), sideText: ui.Hex("#E9E5DD"),
	accent: ui.Hex("#7FC4B3"), accentText: ui.Hex("#8FD0C0"), link: ui.Hex("#7FC4B3"), linkHover: ui.Hex("#A3D8CB"),
	tag: ui.Hex("#E3A27F"), tagBg: ui.Hex("#3A2A22"),
	textSel: ui.Hex("#7FC4B3").Alpha(0.28), selection: ui.Hex("#7FC4B3").Alpha(0.12), calendarDay: ui.Hex("#7FC4B3").Alpha(0.18),
	hover: ui.Hex("#FFFFFF").Alpha(0.05), sideChosen: ui.Hex("#FFFFFF").Alpha(0.07),
	divider: ui.Hex("#2C2B28"), border: ui.Hex("#34322F"), codeBg: ui.Hex("#262522"), codeRim: ui.Hex("#34322F"),
	taskRim: ui.Hex("#8F8A81"), doing: ui.Hex("#E0A04F"), done: ui.Hex("#7FC4B3"), canceled: ui.Hex("#57534D"),
	canceledText: ui.Hex("#A9A39A"), highlight: ui.Hex("#4A3F1A"), shadow: ui.RGBA(0, 0, 0, 0.5),
	bullet: ui.Hex("#3F3D39"), guide: ui.Hex("#2A2927"), checkInk: ui.Hex("#1C1B19"),
}
