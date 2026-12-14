package awscomm

type SMSRequest struct {
	CallbackURL            string         `json:"callback_url"`
	Metadata               map[string]any `json:"metadata"`
	Payload                SMSPayload     `json:"payload"`
	ShortCodeAccountID     string         `json:"short_code_account_id,omitempty"` // SMS-only; selects a short code via the comm service short_codes map (e.g. "default", "axsome_oms"). Absent resolves to "default". Serialized as the top-level "short_code_account_id" field the comm service expects.
	SkipDuplicateDetection bool           `json:"skip_duplicate_detection"`
	IdempotencyKey         string         `json:"idempotency_key,omitempty"` // Optional, max 255 chars. A repeat key from the same service returns the original request (HTTP 200) and sends nothing.
}

type SMSPayload struct {
	ToPhoneNumber string `json:"to_phone_number"`
	Message       string `json:"message"`
	FromType      string `json:"from_type"`
	MediaURL      string `json:"media_url,omitempty"` // Optional public http(s) URL; the comm service sends it to Twilio as MediaUrl (MMS).
}

type VoiceMailRequest struct {
	CallbackURL            string           `json:"callback_url"`
	Payload                VoiceMailPayload `json:"payload"`
	SkipDuplicateDetection bool             `json:"skip_duplicate_detection"`
	Metadata               map[string]any   `json:"metadata"`
	IdempotencyKey         string           `json:"idempotency_key,omitempty"`
}

type VoiceMailPayload struct {
	ToPhoneNumber string `json:"to_phone_number"`
	Message       string `json:"message,omitempty"`
	TwiML         string `json:"twiml,omitempty"`
	// CallerID optionally overrides the Twilio "From" number. It must be one of
	// the numbers in the comm service's allowed_caller_ids allowlist; absent
	// falls back to the configured default from number.
	CallerID string `json:"caller_id,omitempty"`
	// TwilioParams passes Twilio Calls parameters straight through to the
	// provider, keyed by Twilio's own parameter names (e.g. {"Timeout": 30}
	// for ring duration). The service ignores protected keys
	// (To/From/Twiml/StatusCallback). Absent means Twilio's own defaults apply.
	TwilioParams map[string]any `json:"twilio_params,omitempty"`
}

type VoiceCallRequest struct {
	CallbackURL            string           `json:"callback_url"`
	Payload                VoiceCallPayload `json:"payload"`
	SkipDuplicateDetection bool             `json:"skip_duplicate_detection"`
	Metadata               map[string]any   `json:"metadata"`
	IdempotencyKey         string           `json:"idempotency_key,omitempty"`
}

type VoiceCallPayload struct {
	ToPhoneNumber string `json:"to_phone_number"`
	Message       string `json:"message,omitempty"`
	TwiML         string `json:"twiml,omitempty"`
	// AnswerURL makes Twilio fetch the call's TwiML from this URL instead of
	// using TwiML or Message. Set exactly one of AnswerURL, TwiML or Message.
	AnswerURL string `json:"answer_url,omitempty"`
	// CallerID optionally overrides the Twilio "From" number. It must be one of
	// the numbers in the comm service's allowed_caller_ids allowlist; absent
	// falls back to the configured default from number.
	CallerID string `json:"caller_id,omitempty"`
	// TwilioParams passes Twilio Calls parameters straight through to the
	// provider, keyed by Twilio's own parameter names (e.g. {"Timeout": 30}
	// for ring duration). The service ignores protected keys
	// (To/From/Twiml/StatusCallback). Absent means Twilio's own defaults apply.
	TwilioParams map[string]any `json:"twilio_params,omitempty"`
}

type EmailRecipient struct {
	Email string `json:"email"`
	Type  string `json:"type"` // "to", "cc", "bcc"
}

type EmailAttachment struct {
	Type    string `json:"type"`    // MIME type
	Name    string `json:"name"`    // filename
	Content string `json:"content"` // base64 encoded content
}

type EmailRequest struct {
	CallbackURL            string         `json:"callback_url"`
	Payload                EmailPayload   `json:"payload"`
	SkipDuplicateDetection bool           `json:"skip_duplicate_detection"`
	Metadata               map[string]any `json:"metadata"`
	IdempotencyKey         string         `json:"idempotency_key,omitempty"`
}

type EmailPayload struct {
	To                 []EmailRecipient  `json:"to"`
	Subject            string            `json:"subject"`
	HTML               string            `json:"html"`
	Text               string            `json:"text"`
	Attachments        []EmailAttachment `json:"attachments,omitempty"`
	Important          bool              `json:"important"`
	Merge              interface{}       `json:"merge,omitempty"`               // Merge data object
	MergeLanguage      string            `json:"merge_language,omitempty"`      // Template language (e.g., "mandrill")
	MergeVars          interface{}       `json:"merge_vars,omitempty"`          // Per-recipient merge variables
	FromName           string            `json:"from_name,omitempty"`           // Sender name
	FromEmail          string            `json:"from_email,omitempty"`          // Sender email address
	PreserveRecipients *bool             `json:"preserve_recipients,omitempty"` // Whether recipients can see each other
	// BodyFileURL is the s3:// URL of an uploaded JSON body (html, text,
	// attachments, merge_vars). SendEmailWithUploadedBody sets it.
	BodyFileURL string `json:"body_file_url,omitempty"`
}

// emailBodyFile is the JSON uploaded for EmailPayload.BodyFileURL.
type emailBodyFile struct {
	HTML        string            `json:"html,omitempty"`
	Text        string            `json:"text,omitempty"`
	Attachments []EmailAttachment `json:"attachments,omitempty"`
	MergeVars   interface{}       `json:"merge_vars,omitempty"`
}

type FaxRequest struct {
	CallbackURL            string         `json:"callback_url"`
	Payload                FaxPayload     `json:"payload"`
	SkipDuplicateDetection bool           `json:"skip_duplicate_detection"`
	Metadata               map[string]any `json:"metadata"`
	IdempotencyKey         string         `json:"idempotency_key,omitempty"`
}

type FaxPayload struct {
	ToFaxNumber    string `json:"to_fax_number"`
	FileURL        string `json:"file_url,omitempty"`
	StringData     string `json:"string_data,omitempty"`
	StringDataType string `json:"string_data_type,omitempty"`
	HeaderText     string `json:"header_text,omitempty"`
	CallerID       string `json:"caller_id,omitempty"`
}

type Response struct {
	Status        string `json:"status"`          // e.g., "QUEUED"
	CommRequestID string `json:"comm_request_id"` // UUID
	Type          string `json:"type"`            // e.g., "sms", "email", "fax", "voice_mail"
}

// All error responses (400, 401, 404, 500) use the "message" field
type ErrorResponse struct {
	Message string `json:"message"`
}

type PresignedURLResponse struct {
	UploadURL string `json:"upload_url"`
	FileURL   string `json:"file_url"`
}
