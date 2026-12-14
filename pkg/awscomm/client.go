package awscomm

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"slices"
	"time"

	"github.com/phil-inc/pcommon/pkg/network"
)

const (
	// MaxFaxFileSize is the maximum file size allowed for fax (20 MB)
	MaxFaxFileSize = 20 * 1024 * 1024 // 20 MB in bytes

	// DefaultFaxStreamChunkSize is the default read-buffer size used by SendFaxByFileStream (32 KB).
	// Larger values reduce syscall overhead at the cost of more memory per goroutine.
	DefaultFaxStreamChunkSize = 32 * 1024 // 32 KB
	// MaxEmailBodyFileSize is the largest body SendEmailWithUploadedBody uploads (10 MB),
	// the comm service limit for body_file_url.
	MaxEmailBodyFileSize = 10 * 1024 * 1024
)

// uploadTimeout bounds the presigned S3 PUT (up to 20 MB for fax, 10 MB for email).
// Without it a stalled upload blocks the caller forever. A var so tests can shorten it.
var uploadTimeout = 60 * time.Second

// AllowedFileTypes maps file extensions to their MIME content types.
var AllowedFileTypes = map[string]string{
	"pdf":  "application/pdf",
	"docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	"tif":  "image/tiff",
	"jpg":  "image/jpeg",
	"png":  "image/png",
	"txt":  "text/plain",
	"html": "text/html",
	"json": "application/json",
}

// Client represents an AWS communication API client
type Client struct {
	baseURL       string
	serviceName   string
	serviceApiKey string
}

func NewClient(baseURL string, serviceName string, serviceApiKey string) *Client {
	return &Client{
		baseURL:       baseURL,
		serviceApiKey: serviceApiKey,
		serviceName:   serviceName,
	}
}

func (c Client) getAuthHeader() map[string]string {
	credential := fmt.Sprintf("%s:%s", c.serviceName, c.serviceApiKey)
	encoded := base64.StdEncoding.EncodeToString([]byte(credential))
	return map[string]string{
		"Authorization": fmt.Sprintf("Basic %s", encoded),
	}
}

func (c *Client) SendSMS(ctx context.Context, request *SMSRequest) (*Response, error) {
	if request.Payload.ToPhoneNumber == "" {
		return nil, NewError("to_phone_number is required")
	}

	if request.Payload.Message == "" {
		return nil, NewError("message is required")
	}

	if !slices.Contains([]string{SMS_FROM_TYPE_LONG_CODE, SMS_FROM_TYPE_SHORT_CODE, ""}, request.Payload.FromType) {
		return nil, NewError(
			"invalid FromType; accepted values: `short_code`, `long_code`, or empty",
		)
	}

	url, err := c.buildURL("/send/sms")
	if err != nil {
		return nil, err
	}
	return c.sendRequest(ctx, url, request)
}

func (c *Client) SendVoiceMail(ctx context.Context, request *VoiceMailRequest) (*Response, error) {
	if request.Payload.ToPhoneNumber == "" {
		return nil, NewError("to_phone_number is required")
	}

	if request.Payload.Message == "" && request.Payload.TwiML == "" {
		return nil, NewError("message or twiml is required")
	}

	url, err := c.buildURL("/send/voice_mail")
	if err != nil {
		return nil, err
	}
	return c.sendRequest(ctx, url, request)
}

func (c *Client) SendVoiceCall(ctx context.Context, request *VoiceCallRequest) (*Response, error) {
	if request.Payload.ToPhoneNumber == "" {
		return nil, NewError("to_phone_number is required")
	}

	if request.Payload.Message == "" && request.Payload.TwiML == "" && request.Payload.AnswerURL == "" {
		return nil, NewError("answer_url, message or twiml is required")
	}

	url, err := c.buildURL("/send/voice_mail")
	if err != nil {
		return nil, err
	}
	return c.sendRequest(ctx, url, request)
}

func (c *Client) SendEmail(ctx context.Context, request *EmailRequest) (*Response, error) {
	if len(request.Payload.To) == 0 {
		return nil, NewError("at least one recipient is required")
	}

	if request.Payload.Subject == "" {
		return nil, NewError("subject is required")
	}

	if request.Payload.Text == "" && request.Payload.HTML == "" && request.Payload.BodyFileURL == "" {
		return nil, NewError("either text or html content is required")
	}

	url, err := c.buildURL("/send/email")
	if err != nil {
		return nil, err
	}
	return c.sendRequest(ctx, url, request)
}

// SendEmailWithUploadedBody uploads the email body (html, text, attachments,
// merge_vars) to S3 through a presigned URL, then sends the email with
// body_file_url, so a large email does not travel in the send request.
// The caller's request is not changed.
func (c *Client) SendEmailWithUploadedBody(ctx context.Context, request *EmailRequest) (*Response, error) {
	p := request.Payload
	// Same checks as SendEmail, before the upload, so a bad request uploads nothing.
	if len(p.To) == 0 {
		return nil, NewError("at least one recipient is required")
	}

	if p.Subject == "" {
		return nil, NewError("subject is required")
	}

	if p.Text == "" && p.HTML == "" {
		return nil, NewError("either text or html content is required")
	}

	body, err := json.Marshal(emailBodyFile{
		HTML:        p.HTML,
		Text:        p.Text,
		Attachments: p.Attachments,
		MergeVars:   p.MergeVars,
	})
	if err != nil {
		return nil, WrapError(err, "failed to encode email body")
	}

	if len(body) > MaxEmailBodyFileSize {
		return nil, NewError(fmt.Sprintf("email body exceeds maximum allowed size of 10 MB (got %d bytes)", len(body)))
	}

	fileURL, err := c.uploadContent(ctx, body, "json", AllowedFileTypes["json"])
	if err != nil {
		return nil, err
	}

	sent := *request
	sent.Payload.HTML = ""
	sent.Payload.Text = ""
	sent.Payload.Attachments = nil
	sent.Payload.MergeVars = nil
	sent.Payload.BodyFileURL = fileURL
	return c.SendEmail(ctx, &sent)
}

func (c *Client) SendFax(ctx context.Context, request *FaxRequest) (*Response, error) {
	if request.Payload.ToFaxNumber == "" {
		return nil, NewError("to_fax_number is required")
	}

	if request.Payload.FileURL == "" && request.Payload.StringData == "" {
		return nil, NewError("FileURL or StringData is required")
	}

	url, err := c.buildURL("/send/fax")
	if err != nil {
		return nil, err
	}
	return c.sendRequest(ctx, url, request)
}

// SendFaxByContentBytes sends a fax using byte content (e.g., PDF bytes)
// Phaxio Legacy V2
// It uploads the content to S3 via presigned URL and then sends the fax.
// fileExtension and contentType default to "pdf" / "application/pdf" if empty.
// See AllowedFileTypes for supported formats.
// WARNING: This function loads the entire file content into memory. For large files,
// this may consume significant memory. Maximum file size is 20 MB.
func (c *Client) SendFaxByContentBytes(ctx context.Context, request *FaxRequest, contentBytes []byte, fileExtension, contentType string) (*Response, error) {

	if request.Payload.ToFaxNumber == "" {
		return nil, NewError("to_fax_number is required")
	}

	if len(contentBytes) == 0 {
		return nil, NewError("content_bytes is required")
	}

	if len(contentBytes) > MaxFaxFileSize {
		return nil, NewError(fmt.Sprintf("file size exceeds maximum allowed size of 20 MB (got %d bytes)", len(contentBytes)))
	}

	if fileExtension == "" {
		fileExtension = "pdf"
	}

	if contentType == "" {
		contentType = AllowedFileTypes[fileExtension]
	}

	fileURL, err := c.uploadContent(ctx, contentBytes, fileExtension, contentType)
	if err != nil {
		return nil, err
	}

	request.Payload.FileURL = fileURL
	return c.SendFax(ctx, request)
}

// uploadContent PUTs content to a presigned S3 URL and returns its s3:// file URL.
func (c *Client) uploadContent(ctx context.Context, content []byte, fileExtension, contentType string) (string, error) {
	presigned, err := c.GetPresignedURL(ctx, fileExtension, contentType)
	if err != nil {
		return "", WrapError(err, "failed to get presigned URL")
	}

	// Upload content to S3 using PUT request
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, presigned.UploadURL, bytes.NewReader(content))
	if err != nil {
		return "", WrapError(err, "failed to create upload request")
	}
	req.Header.Set("Content-Type", contentType)

	// Use default http client for S3 upload (not using network.HTTPRequest since S3 doesn't return JSON)
	client := &http.Client{Timeout: uploadTimeout}
	resp, err := client.Do(req)
	if err != nil {
		return "", WrapError(err, "failed to upload content")
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return "", NewError(fmt.Sprintf("upload failed with status %d: %s", resp.StatusCode, string(body)))
	}

	return presigned.FileURL, nil
}

// SendFaxByFileName sends a fax using a file from the local filesystem
// Phaxio Legacy V2
// It reads the file, uploads it to S3 via presigned URL, and then sends the fax
// WARNING: This function loads the entire file into memory (not chunked/streamed).
// For large files, this may consume significant memory. Maximum file size is 20 MB.
func (c *Client) SendFaxByFileName(ctx context.Context, request *FaxRequest, fileName string) (*Response, error) {
	if request.Payload.ToFaxNumber == "" {
		return nil, NewError("to_fax_number is required")
	}

	if fileName == "" {
		return nil, NewError("file_name is required")
	}

	contentBytes, err := os.ReadFile(fileName)
	if err != nil {
		return nil, WrapError(err, "failed to read file")
	}

	// Extract file extension from the filename (e.g., "document.pdf" -> "pdf")
	ext := path.Ext(fileName)
	if ext != "" {
		ext = ext[1:] // remove leading dot
	}

	return c.SendFaxByContentBytes(ctx, request, contentBytes, ext, "")
}

func (c *Client) GetPresignedURL(ctx context.Context, fileExtension, contentType string) (*PresignedURLResponse, error) {
	if fileExtension == "" {
		fileExtension = "pdf"
	}

	if contentType == "" {
		contentType = AllowedFileTypes[fileExtension]
	}

	url := fmt.Sprintf("%s/upload/presigned-url?file_extension=%s&content_type=%s", c.baseURL, fileExtension, contentType)
	headers := c.getAuthHeader()

	// Use empty struct for GET request (no body)
	type EmptyRequest struct{}
	response, err := network.HTTPRequest[EmptyRequest, PresignedURLResponse](
		ctx,
		http.MethodGet,
		url,
		EmptyRequest{},
		headers,
		30, // 30 second timeout
	)
	if err != nil {
		return nil, WrapError(err, "failed to get presigned URL")
	}

	return &response, nil
}

func (c *Client) buildURL(p string) (string, error) {
	base, err := url.Parse(c.baseURL)
	if err != nil {
		return "", err
	}

	base.Path = path.Join(base.Path, p)
	return base.String(), nil
}

func (c *Client) sendRequest(ctx context.Context, url string, payload interface{}) (*Response, error) {
	headers := c.getAuthHeader()

	// Use type assertion to determine the payload type and call HTTPRequest accordingly
	var response Response
	var err error

	switch req := payload.(type) {
	case *SMSRequest:
		response, err = network.HTTPRequest[*SMSRequest, Response](
			ctx, http.MethodPost, url, req, headers, 30,
		)
	case *VoiceMailRequest:
		response, err = network.HTTPRequest[*VoiceMailRequest, Response](
			ctx, http.MethodPost, url, req, headers, 30,
		)
	case *VoiceCallRequest:
		response, err = network.HTTPRequest[*VoiceCallRequest, Response](
			ctx, http.MethodPost, url, req, headers, 30,
		)
	case *EmailRequest:
		response, err = network.HTTPRequest[*EmailRequest, Response](
			ctx, http.MethodPost, url, req, headers, 30,
		)
	case *FaxRequest:
		response, err = network.HTTPRequest[*FaxRequest, Response](
			ctx, http.MethodPost, url, req, headers, 30,
		)
	default:
		return nil, NewError("unsupported request type")
	}

	if err != nil {
		return nil, WrapError(err, "failed to send request")
	}

	return &response, nil
}
