package instanceconfig

// Keys of instance settings. Every feature reads and writes settings
// through these constants, so a key is spelled in exactly one place.
const (
	// KeyInstanceName is the instance's display name (JSON string).
	KeyInstanceName = "instance.name"
	// KeyInstanceDomain is the public domain set in the setup wizard or
	// Admin panel (JSON string). DOMAIN in .env takes precedence.
	KeyInstanceDomain = "instance.domain"
	// KeyRegistrationMode is "open", "invite_only" or "closed" (JSON string).
	KeyRegistrationMode = "registration.mode"
	// KeySetupCompletedAt is when setup finished (JSON timestamp). Its
	// presence is what marks setup as complete.
	KeySetupCompletedAt = "setup.completed_at"
	// KeySMTP is the mail server configuration (JSON mail.SMTPConfig).
	KeySMTP = "smtp"
	// KeyAttachmentMaxBytes is the instance's attachment limit in bytes
	// (JSON number), set in the Admin panel.
	KeyAttachmentMaxBytes = "uploads.attachment_max_bytes"
	// KeyLinkPreviewProxy turns the web app's link preview proxy on
	// (JSON boolean); off unless the admin turns it on.
	KeyLinkPreviewProxy = "previews.proxy_enabled"
	// KeyReportsToAdmins sends every server's reports to the instance admins
	// too, not only those its moderators pass on (JSON boolean).
	KeyReportsToAdmins = "reports.to_admins"
	// KeyFederation is which instances this one federates with (JSON
	// FederationPolicy); open to everyone but the blocked by default.
	KeyFederation = "federation.policy"
	// KeyPushMode is "official", "self_hosted" or "off" (JSON string).
	KeyPushMode = "push.mode"
	// KeyVoice is the voice transport mode and P2P cap (JSON VoicePolicy).
	KeyVoice = "voice.policy"
)
