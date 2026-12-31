package activity

import "github.com/google/uuid"

// The details an action can have. Every field is a count, an id, or a word from
// the product's own vocabulary (a role, a technical name, a status): never what
// somebody wrote.
type (
	// None is for an action that needs no detail.
	None struct{}
	// Count is how many there were.
	Count struct {
		Count int `json:"count"`
	}
	// Changed is the technical names of what changed, or none when it has no
	// name, such as an order.
	Changed struct {
		Fields []string `json:"fields,omitempty"`
	}
	// Role is the role somebody has now, and the one before where that is told.
	Role struct {
		From string `json:"from,omitempty"`
		Role string `json:"role,omitempty"`
	}
	// Comment is which comment on the page it is about.
	Comment struct {
		Comment uuid.UUID `json:"comment"`
	}
	// Field is which field of the component it is about.
	Field struct {
		Field string `json:"field"`
	}
	// FieldRenamed is a field's technical name before and after.
	FieldRenamed struct {
		From string `json:"from"`
		To   string `json:"to"`
	}
	// File is what kind of file it is: image, video, audio or document.
	File struct {
		Type string `json:"type"`
	}
	// Required is whether a rule is on now.
	Required struct {
		Required bool `json:"required"`
	}
	// CallFailed is the status a webhook's last call got, or 0 for no answer,
	// and the pages whose publish it told of, the newest first, with how many
	// they were: Pages is cut short, Count is not.
	CallFailed struct {
		Status int         `json:"status" see:"developer"`
		Pages  []uuid.UUID `json:"pages,omitempty"`
		Count  int         `json:"count,omitempty"`
	}
	// Moved is which way a project went, seen from the organisation whose entry
	// it is: in or out. The other organisation is not named.
	Moved struct {
		Direction string `json:"direction"`
	}
)

// The directions of Moved.
const (
	MovedIn  = "in"
	MovedOut = "out"
)

// The list of actions. A row follows its page: See is who may open the page the
// entry is about.
//
// Pages, with the page as the target. Comments and reviews are about a page
// too.
var (
	DocumentCreated           = named[None](page("document.created"))
	DocumentDraftSaved        = named[None](page("document.draft_saved"))
	DocumentPublished         = named[None](page("document.published"))
	DocumentUnpublished       = named[None](page("document.unpublished"))
	DocumentScheduled         = named[None](page("document.scheduled"))
	DocumentScheduleCancelled = named[None](page("document.schedule_cancelled")) //nolint:misspell // the name in US-R139
	DocumentChangesDiscarded  = named[None](page("document.changes_discarded"))
	DocumentVersionRestored   = named[None](page("document.version_restored"))
	DocumentSlugChanged       = named[None](page("document.slug_changed"))
	DocumentRenamed           = named[None](page("document.renamed"))
	DocumentMoved             = named[None](page("document.moved"))
	DocumentTagsChanged       = named[None](page("document.tags_changed"))
	DocumentDuplicated        = named[None](page("document.duplicated"))
	DocumentDeleted           = named[None](page("document.deleted"))
	DocumentRestored          = named[None](page("document.restored"))
	DocumentPurged            = named[None](page("document.purged"))

	ReviewSent     = named[None](page("review.sent"))
	ReviewApproved = named[None](page("review.approved"))
	ReviewSentBack = named[None](page("review.sent_back"))

	FolderCreated = named[None](Definition{Name: "folder.created", Kind: Pages, TargetType: "folder"})
	FolderRenamed = named[None](Definition{Name: "folder.renamed", Kind: Pages, TargetType: "folder"})
	FolderDeleted = named[None](Definition{Name: "folder.deleted", Kind: Pages, TargetType: "folder"})

	CommentCreated  = named[Comment](comment("comment.created"))
	CommentReplied  = named[Comment](comment("comment.replied"))
	CommentEdited   = named[Comment](comment("comment.edited"))
	CommentDeleted  = named[Comment](comment("comment.deleted"))
	CommentResolved = named[Comment](comment("comment.resolved"))
	CommentReopened = named[Comment](comment("comment.reopened"))
)

func page(name string) Definition {
	return Definition{Name: name, Kind: Pages, TargetType: "document"}
}

func comment(name string) Definition {
	return Definition{Name: name, Kind: Comments, TargetType: "document"}
}

// Media. A file's name is not kept, so a file has no title.
var (
	MediaUploaded = nameless[File](file("media.uploaded"))
	MediaUpdated  = nameless[Changed](file("media.updated"))
	MediaMoved    = nameless[None](file("media.moved"))
	MediaReplaced = nameless[File](file("media.replaced"))
	MediaDeleted  = nameless[None](file("media.deleted"))
	MediaRestored = nameless[None](file("media.restored"))
	MediaPurged   = nameless[None](file("media.purged"))

	MediaFolderCreated = named[None](Definition{Name: "media.folder_created", Kind: Media, TargetType: "media_folder"})
	MediaFolderRenamed = named[None](Definition{Name: "media.folder_renamed", Kind: Media, TargetType: "media_folder"})
	MediaFolderDeleted = named[None](Definition{Name: "media.folder_deleted", Kind: Media, TargetType: "media_folder"})
)

func file(name string) Definition {
	return Definition{Name: name, Kind: Media, TargetType: "asset"}
}

// Components, with their fields, and lists and tags. A field's entry has the
// component as its target.
var (
	ComponentCreated = named[None](component("component.created"))
	ComponentUpdated = named[Changed](component("component.updated"))
	ComponentRenamed = named[None](component("component.renamed"))
	ComponentDeleted = named[None](component("component.deleted"))

	FieldAdded       = named[Field](component("field.added"))
	FieldRenamedTo   = named[FieldRenamed](component("field.renamed"))
	FieldTypeChanged = named[Field](component("field.type_changed"))
	FieldDeleted     = named[Field](component("field.deleted"))
	FieldRestored    = named[Field](component("field.restored"))

	ListCreated      = named[None](list("list.created"))
	ListRenamed      = named[None](list("list.renamed"))
	ListDeleted      = named[None](list("list.deleted"))
	ListEntriesAdded = named[Count](list("list.entries_added"))
	ListEntryUpdated = named[None](list("list.entry_updated"))
	ListEntryMoved   = named[None](list("list.entry_moved"))
	ListEntryDeleted = named[None](list("list.entry_deleted"))
	ListImported     = named[Count](list("list.imported"))

	TagCreated = named[None](tag("tag.created"))
	TagRenamed = named[None](tag("tag.renamed"))
	// TagDeleted counts the pages and files that carried the tag.
	TagDeleted = named[Count](tag("tag.deleted"))
)

func component(name string) Definition {
	return Definition{Name: name, Kind: Components, TargetType: "component"}
}

func list(name string) Definition {
	return Definition{Name: name, Kind: Components, TargetType: "list"}
}

func tag(name string) Definition {
	return Definition{Name: name, Kind: Components, TargetType: "tag"}
}

// Settings: global settings, the project's own, and API keys.
var (
	GlobalDraftSaved        = named[None](global("global.draft_saved"))
	GlobalPublished         = named[None](global("global.published"))
	GlobalChangesDiscarded  = named[None](global("global.changes_discarded"))
	GlobalVersionRestored   = named[None](global("global.version_restored"))
	GlobalRenamed           = named[None](global("global.renamed"))
	GlobalNavigationCreated = named[None](global("global.navigation_created"))
	GlobalNavigationRenamed = named[None](global("global.navigation_renamed"))
	GlobalNavigationRemoved = named[None](global("global.navigation_removed"))

	ProjectUpdated             = named[Changed](setting("project.updated", Everyone))
	ProjectLanguagesChanged    = named[Count](setting("project.languages_changed", Everyone))
	ProjectMediaRulesChanged   = named[None](setting("project.media_rules_changed", Everyone))
	ProjectPreviewAddressesSet = named[Count](setting("project.preview_addresses_set", Everyone))
	ProjectApprovalRequiredSet = named[Required](setting("project.approval_required_set", Everyone))
	ProjectExported            = named[None](setting("project.exported", Admins))
	ActivityExported           = named[None](setting("activity.exported", Admins))
	// ProjectDuplicated is an entry of the project that was copied.
	ProjectDuplicated = named[None](setting("project.duplicated", Admins))

	// An API key's title is the name somebody gave it, never a part of the key.
	APIKeyCreated = named[None](Definition{Name: "apikey.created", Kind: Settings, See: Developers, TargetType: "api_key"})
	APIKeyRevoked = named[None](Definition{Name: "apikey.revoked", Kind: Settings, See: Developers, TargetType: "api_key"})
)

func global(name string) Definition {
	return Definition{Name: name, Kind: Settings, TargetType: "global"}
}

func setting(name string, see Audience) Definition {
	return Definition{Name: name, Kind: Settings, See: see, TargetType: "project"}
}

// Webhooks. Everything a Publisher may see is on the page with Run now: that
// one was run, and that one failed.
var (
	WebhookCreated       = named[None](webhook("webhook.created", Developers))
	WebhookUpdated       = named[None](webhook("webhook.updated", Developers))
	WebhookDeleted       = named[None](webhook("webhook.deleted", Developers))
	WebhookSecretRenewed = named[None](webhook("webhook.secret_renewed", Developers))
	WebhookRetried       = named[None](webhook("webhook.retried", Developers))
	WebhookRun           = named[None](webhook("webhook.run", Publishers))
	WebhookFailed        = named[CallFailed](webhook("webhook.failed", Publishers))
)

func webhook(name string, see Audience) Definition {
	return Definition{Name: name, Kind: Webhooks, See: see, TargetType: "webhook"}
}

// The members of a project. The target is the person, by id.
var (
	MemberInvited     = nameless[Role](Definition{Name: "member.invited", Kind: People, See: Admins, TargetType: "invitation"})
	MemberAdded       = nameless[Role](member("member.added"))
	MemberRoleChanged = nameless[Role](member("member.role_changed"))
	MemberDisabled    = nameless[None](member("member.disabled"))
	MemberEnabled     = nameless[None](member("member.enabled"))
	MemberRemoved     = nameless[None](member("member.removed"))
	MemberLeft        = nameless[None](member("member.left"))
)

func member(name string) Definition {
	return Definition{Name: name, Kind: People, See: Admins, TargetType: "person"}
}

// An organisation's own entries, for its owners and admins. A project named
// here is the target, with its name as the title: the entry stays when the
// project is gone.
var (
	OrganisationCreated     = named[None](organisation("organisation.created"))
	OrganisationRenamed     = named[None](organisation("organisation.renamed"))
	OrganisationSlugChanged = named[None](organisation("organisation.slug_changed"))
	OrganisationDeleted     = named[None](organisation("organisation.deleted"))
	OrganisationRestored    = named[None](organisation("organisation.restored"))

	OrgMemberAdded       = nameless[Role](orgMember("organisation.member_added"))
	OrgMemberRoleChanged = nameless[Role](orgMember("organisation.member_role_changed"))
	OrgMemberDisabled    = nameless[None](orgMember("organisation.member_disabled"))
	OrgMemberEnabled     = nameless[None](orgMember("organisation.member_enabled"))
	OrgMemberRemoved     = nameless[None](orgMember("organisation.member_removed"))
	OrgMemberLeft        = nameless[None](orgMember("organisation.member_left"))

	InvitationCreated  = nameless[Role](invitation("invitation.created"))
	InvitationRenewed  = nameless[Role](invitation("invitation.renewed"))
	InvitationRevoked  = nameless[None](invitation("invitation.revoked"))
	InvitationAccepted = nameless[None](invitation("invitation.accepted"))
	InvitationDeclined = nameless[None](invitation("invitation.declined"))

	ProjectCreated  = named[None](orgProject("project.created"))
	ProjectRenamed  = named[None](orgProject("project.renamed"))
	ProjectDeleted  = named[None](orgProject("project.deleted"))
	ProjectRestored = named[None](orgProject("project.restored"))
	ProjectPurged   = named[None](orgProject("project.purged"))
	// ProjectMoved is one entry in each of the two organisations.
	ProjectMoved = named[Moved](orgProject("project.moved"))
)

func organisation(name string) Definition {
	return Definition{Name: name, Scope: InOrganisation, Kind: Organisation, See: OrgAdmins, TargetType: "organisation"}
}

func orgMember(name string) Definition {
	return Definition{Name: name, Scope: InOrganisation, Kind: People, See: OrgAdmins, TargetType: "person"}
}

func invitation(name string) Definition {
	return Definition{Name: name, Scope: InOrganisation, Kind: People, See: OrgAdmins, TargetType: "invitation"}
}

func orgProject(name string) Definition {
	return Definition{Name: name, Scope: InOrganisation, Kind: Projects, See: OrgAdmins, TargetType: "project"}
}
