package icons

import (
	"slices"
	"strings"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/icons/lucide"
)

// Name is a freedesktop icon name. Custom literal names are also accepted.
type Name string

const (
	Folder      Name = "folder"
	FolderOpen  Name = "folder-open"
	NewFolder   Name = "folder-new"
	File        Name = "text-x-generic"
	NewFile     Name = "document-new"
	Save        Name = "document-save"
	Home        Name = "user-home"
	Back        Name = "go-previous"
	Forward     Name = "go-next"
	Up          Name = "go-up"
	Refresh     Name = "view-refresh"
	Search      Name = "edit-find"
	Settings    Name = "preferences-system"
	Trash       Name = "user-trash"
	Copy        Name = "edit-copy"
	Cut         Name = "edit-cut"
	Paste       Name = "edit-paste"
	Edit        Name = "document-edit"
	Print       Name = "document-print"
	Download    Name = "go-down"
	Upload      Name = "go-top"
	Check       Name = "emblem-ok"
	Add         Name = "list-add"
	Remove      Name = "list-remove"
	Close       Name = "window-close"
	Menu        Name = "open-menu"
	Grid        Name = "view-grid"
	List        Name = "view-list-details"
	Preview     Name = "view-preview"
	Info        Name = "dialog-information"
	Help        Name = "help-browser"
	Star        Name = "starred"
	Drive       Name = "drive-harddisk"
	Network     Name = "network-workgroup"
	Server      Name = "network-server"
	Desktop     Name = "user-desktop"
	Downloads   Name = "folder-download"
	Documents   Name = "folder-documents"
	Music       Name = "folder-music"
	Pictures    Name = "folder-pictures"
	Videos      Name = "folder-videos"
	Image       Name = "image-x-generic"
	Audio       Name = "audio-x-generic"
	Video       Name = "video-x-generic"
	Code        Name = "text-x-script"
	PDF         Name = "application-pdf"
	Archive     Name = "package-x-generic"
	Application Name = "application-x-executable"
)

type definition struct {
	icon    *goi.Icon
	symbol  string // SF Symbols
	fluent  rune   // Segoe Fluent Icons / MDL2 Assets
	android string // framework drawable
}

var catalog = map[Name]definition{
	Folder:      {lucide.Folder, "folder", 0xe8b7, ""},
	FolderOpen:  {lucide.FolderOpen, "folder.fill", 0xe838, ""},
	NewFolder:   {lucide.NewFolder, "folder.badge.plus", 0xe8f4, ""},
	File:        {lucide.File, "doc", 0xe7c3, ""},
	NewFile:     {lucide.NewFile, "doc.badge.plus", 0xe8a5, "ic_menu_add"},
	Save:        {lucide.Save, "square.and.arrow.down", 0xe74e, "ic_menu_save"},
	Home:        {lucide.Home, "house", 0xe80f, "ic_menu_mylocation"},
	Back:        {lucide.Back, "chevron.left", 0xe72b, "ic_media_previous"},
	Forward:     {lucide.Forward, "chevron.right", 0xe72a, "ic_media_next"},
	Up:          {lucide.Up, "arrow.up", 0xe74a, ""},
	Refresh:     {lucide.Refresh, "arrow.clockwise", 0xe72c, "ic_popup_sync"},
	Search:      {lucide.Search, "magnifyingglass", 0xe721, "ic_menu_search"},
	Settings:    {lucide.Settings, "gearshape", 0xe713, "ic_menu_preferences"},
	Trash:       {lucide.Trash, "trash", 0xe74d, "ic_menu_delete"},
	Copy:        {lucide.Copy, "doc.on.doc", 0xe8c8, "ic_menu_copy"},
	Cut:         {lucide.Cut, "scissors", 0xe8c6, "ic_menu_cut"},
	Paste:       {lucide.Paste, "doc.on.clipboard", 0xe77f, "ic_menu_paste"},
	Edit:        {lucide.Edit, "pencil", 0xe70f, "ic_menu_edit"},
	Print:       {lucide.Print, "printer", 0xe749, ""},
	Download:    {lucide.Download, "arrow.down", 0xe896, "stat_sys_download"},
	Upload:      {lucide.Upload, "arrow.up", 0xe898, "stat_sys_upload"},
	Check:       {lucide.Check, "checkmark", 0xe73e, "checkbox_on_background"},
	Add:         {lucide.Plus, "plus", 0xe710, "ic_menu_add"},
	Remove:      {lucide.Minus, "minus", 0xe738, ""},
	Close:       {lucide.X, "xmark", 0xe711, "ic_menu_close_clear_cancel"},
	Menu:        {lucide.Menu, "line.3.horizontal", 0xe700, "ic_menu_more"},
	Grid:        {lucide.Grid, "square.grid.2x2", 0xe80a, ""},
	List:        {lucide.List, "list.bullet", 0xea37, ""},
	Preview:     {lucide.Preview, "eye", 0xe7b3, "ic_menu_view"},
	Info:        {lucide.Info, "info.circle", 0xe946, "ic_menu_info_details"},
	Help:        {lucide.Help, "questionmark.circle", 0xe897, "ic_menu_help"},
	Star:        {lucide.Star, "star", 0xe734, "btn_star_big_on"},
	Drive:       {lucide.Drive, "externaldrive", 0xeda2, ""},
	Network:     {lucide.Network, "network", 0xe968, ""},
	Server:      {lucide.Server, "server.rack", 0xe968, ""},
	Desktop:     {lucide.Desktop, "desktopcomputer", 0xe7f4, ""},
	Downloads:   {lucide.Download, "arrow.down.circle", 0xe896, "stat_sys_download"},
	Documents:   {lucide.Text, "doc.text", 0xe8a5, ""},
	Music:       {lucide.Music, "music.note", 0xe8d6, "ic_media_play"},
	Pictures:    {lucide.Photos, "photo", 0xe91b, "ic_menu_gallery"},
	Videos:      {lucide.Movies, "film", 0xe714, "ic_media_play"},
	Image:       {lucide.Picture, "photo", 0xe91b, "ic_menu_gallery"},
	Audio:       {lucide.Audio, "waveform", 0xe8d6, "ic_media_play"},
	Video:       {lucide.Video, "film", 0xe714, "ic_media_play"},
	Code:        {lucide.Code, "chevron.left.forwardslash.chevron.right", 0xe943, ""},
	PDF:         {lucide.Text, "doc.richtext", 0xea90, ""},
	Archive:     {lucide.Archive, "doc.zipper", 0xf012, ""},
	Application: {lucide.Package, "app", 0xe71d, "sym_def_app_icon"},
}

// Names lists the portable names with bundled fallbacks.
func Names() []Name {
	names := make([]Name, 0, len(catalog))
	for n := range catalog {
		names = append(names, n)
	}
	slices.Sort(names)
	return names
}

func generic(m string) Name {
	group, sub, _ := strings.Cut(m, "/")
	switch group {
	case "image":
		return Image
	case "video":
		return Video
	case "audio":
		return Audio
	case "inode":
		if sub == "directory" {
			return Folder
		}
	}
	switch sub {
	case "pdf":
		return PDF
	case "zip", "gzip", "x-bzip2", "x-xz", "x-tar", "x-7z-compressed", "vnd.rar", "x-rar", "zstd":
		return Archive
	case "json", "javascript", "x-go", "xml", "x-python", "x-shellscript", "html", "css":
		return Code
	case "x-executable", "x-msdownload", "vnd.microsoft.portable-executable":
		return Application
	}
	return File
}
