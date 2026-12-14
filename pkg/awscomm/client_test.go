package awscomm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var baseURL = "sdfh"
var serviceName = "test-service"
var serviceApiKey = "secret-key"

func TestNewClient(t *testing.T) {
	client := NewClient(baseURL, serviceName, serviceApiKey)

	assert.NotNil(t, client)
	assert.NotEmpty(t, client.baseURL)
	assert.NotEmpty(t, client.serviceName)
	assert.NotEmpty(t, client.serviceApiKey)
}

func TestSendSMS_ValidationErrors(t *testing.T) {
	client := NewClient(baseURL, serviceName, serviceApiKey)
	ctx := context.Background()

	tests := []struct {
		name        string
		request     *SMSRequest
		expectError bool
	}{
		{
			name: "missing phone number",
			request: &SMSRequest{
				CallbackURL: "https://example.com/callback",
				Payload: SMSPayload{
					ToPhoneNumber: "",
					Message:       "Test message",
				},
			},
			expectError: true,
		},
		{
			name: "missing message",
			request: &SMSRequest{
				CallbackURL: "https://example.com/callback",
				Payload: SMSPayload{
					ToPhoneNumber: "+17609579111",
					Message:       "",
				},
			},
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := client.SendSMS(ctx, tt.request)
			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestSendSMS_ShortCodeAccountIDSerialization(t *testing.T) {
	t.Run("omitted ShortCodeAccountID is absent from request body", func(t *testing.T) {
		var body map[string]any
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "/send/sms", r.URL.Path)
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))

			w.Header().Set("Content-Type", "application/json")
			_, err := w.Write([]byte(`{"status":"QUEUED","comm_request_id":"sms-test","type":"sms"}`))
			require.NoError(t, err)
		}))
		defer server.Close()

		client := NewClient(server.URL, serviceName, serviceApiKey)
		_, err := client.SendSMS(context.Background(), &SMSRequest{
			CallbackURL: "https://example.com/callback",
			Payload: SMSPayload{
				ToPhoneNumber: "+17609579111",
				Message:       "Test message",
			},
		})

		require.NoError(t, err)
		assert.NotContains(t, body, "short_code_account_id")
	})

	t.Run("set ShortCodeAccountID is present at top level of request body", func(t *testing.T) {
		var body map[string]any
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "/send/sms", r.URL.Path)
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))

			w.Header().Set("Content-Type", "application/json")
			_, err := w.Write([]byte(`{"status":"QUEUED","comm_request_id":"sms-test","type":"sms"}`))
			require.NoError(t, err)
		}))
		defer server.Close()

		client := NewClient(server.URL, serviceName, serviceApiKey)
		_, err := client.SendSMS(context.Background(), &SMSRequest{
			CallbackURL: "https://example.com/callback",
			Payload: SMSPayload{
				ToPhoneNumber: "+17609579111",
				Message:       "Test message",
			},
			ShortCodeAccountID: "axsome_oms",
		})

		require.NoError(t, err)
		assert.Equal(t, "axsome_oms", body["short_code_account_id"])
		// Ensure the field is top-level, not nested inside payload.
		smsPayload, ok := body["payload"].(map[string]any)
		require.True(t, ok)
		assert.NotContains(t, smsPayload, "short_code_account_id")
	})
}

func TestSendVoiceMail_ValidationErrors(t *testing.T) {
	client := NewClient(baseURL, serviceName, serviceApiKey)
	ctx := context.Background()

	tests := []struct {
		name        string
		request     *VoiceMailRequest
		expectError bool
	}{
		{
			name: "missing phone number",
			request: &VoiceMailRequest{
				CallbackURL: "https://example.com/callback",
				Payload: VoiceMailPayload{
					ToPhoneNumber: "",
					Message:       "Test message",
				},
			},
			expectError: true,
		},
		{
			name: "missing message and twiml",
			request: &VoiceMailRequest{
				CallbackURL: "https://example.com/callback",
				Payload: VoiceMailPayload{
					ToPhoneNumber: "+17609579111",
					Message:       "",
				},
			},
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := client.SendVoiceMail(ctx, tt.request)
			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestSendVoiceMail_AllowsTwiMLPayload(t *testing.T) {
	var captured VoiceMailRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/send/voice_mail", r.URL.Path)
		require.NoError(t, json.NewDecoder(r.Body).Decode(&captured))

		w.Header().Set("Content-Type", "application/json")
		_, err := w.Write([]byte(`{"status":"QUEUED","comm_request_id":"voice-mail-test","type":"voice_mail"}`))
		require.NoError(t, err)
	}))
	defer server.Close()

	client := NewClient(server.URL, serviceName, serviceApiKey)
	resp, err := client.SendVoiceMail(context.Background(), &VoiceMailRequest{
		CallbackURL: "https://example.com/callback",
		Payload: VoiceMailPayload{
			ToPhoneNumber: "+17609579111",
			TwiML:         `<?xml version="1.0" encoding="UTF-8"?><Response><Say>Hello</Say></Response>`,
		},
	})

	require.NoError(t, err)
	assert.Equal(t, "voice-mail-test", resp.CommRequestID)
	assert.Equal(t, "+17609579111", captured.Payload.ToPhoneNumber)
	assert.Equal(t, `<?xml version="1.0" encoding="UTF-8"?><Response><Say>Hello</Say></Response>`, captured.Payload.TwiML)
	assert.Empty(t, captured.Payload.Message)
}

func TestVoiceMailRequest_MarshalsTwiMLPayload(t *testing.T) {
	req := VoiceMailRequest{
		CallbackURL: "https://example.com/callback",
		Payload: VoiceMailPayload{
			ToPhoneNumber: "+18024712700",
			TwiML:         `<?xml version="1.0" encoding="UTF-8"?><Response><Say>Hello</Say></Response>`,
		},
		Metadata: map[string]any{
			"order_number": "1234-1234-1234",
		},
	}

	raw, err := json.Marshal(req)
	require.NoError(t, err)

	var payload map[string]any
	require.NoError(t, json.Unmarshal(raw, &payload))

	voicePayload := payload["payload"].(map[string]any)
	assert.Equal(t, "+18024712700", voicePayload["to_phone_number"])
	assert.Equal(t, req.Payload.TwiML, voicePayload["twiml"])
	assert.NotContains(t, voicePayload, "message")
}

func TestFaxPayload_CallerIDSerialization(t *testing.T) {
	raw, err := json.Marshal(FaxPayload{ToFaxNumber: "+15555550100"})
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "caller_id")

	raw, err = json.Marshal(FaxPayload{ToFaxNumber: "+15555550100", CallerID: "+15555550101"})
	require.NoError(t, err)
	assert.Contains(t, string(raw), `"caller_id":"+15555550101"`)
}

func TestSMSPayload_MediaURLSerialization(t *testing.T) {
	raw, err := json.Marshal(SMSPayload{ToPhoneNumber: "+15555550100", Message: "hi"})
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "media_url")

	raw, err = json.Marshal(SMSPayload{ToPhoneNumber: "+15555550100", Message: "hi", MediaURL: "https://phil.us/vcard"})
	require.NoError(t, err)
	assert.Contains(t, string(raw), `"media_url":"https://phil.us/vcard"`)
}

func TestVoiceCallPayload_AnswerURLSerialization(t *testing.T) {
	raw, err := json.Marshal(VoiceCallPayload{ToPhoneNumber: "+15555550100", TwiML: "<Response/>"})
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "answer_url")

	raw, err = json.Marshal(VoiceCallPayload{ToPhoneNumber: "+15555550100", AnswerURL: "https://example.com/answer"})
	require.NoError(t, err)
	assert.Contains(t, string(raw), `"answer_url":"https://example.com/answer"`)
}

func TestSendVoiceCall_ValidationErrors(t *testing.T) {
	client := NewClient(baseURL, serviceName, serviceApiKey)
	ctx := context.Background()

	tests := []struct {
		name        string
		request     *VoiceCallRequest
		expectError bool
	}{
		{
			name: "missing phone number",
			request: &VoiceCallRequest{
				CallbackURL: "https://example.com/callback",
				Payload: VoiceCallPayload{
					ToPhoneNumber: "",
					Message:       "Test message",
				},
			},
			expectError: true,
		},
		{
			name: "missing message and twiml",
			request: &VoiceCallRequest{
				CallbackURL: "https://example.com/callback",
				Payload: VoiceCallPayload{
					ToPhoneNumber: "+17609579111",
					Message:       "",
				},
			},
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := client.SendVoiceCall(ctx, tt.request)
			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestSendVoiceCall_AllowsTwiMLPayload(t *testing.T) {
	var captured VoiceCallRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/send/voice_mail", r.URL.Path)
		require.NoError(t, json.NewDecoder(r.Body).Decode(&captured))

		w.Header().Set("Content-Type", "application/json")
		_, err := w.Write([]byte(`{"status":"QUEUED","comm_request_id":"voice-call-test","type":"voice_mail"}`))
		require.NoError(t, err)
	}))
	defer server.Close()

	client := NewClient(server.URL, serviceName, serviceApiKey)
	resp, err := client.SendVoiceCall(context.Background(), &VoiceCallRequest{
		CallbackURL: "https://example.com/callback",
		Payload: VoiceCallPayload{
			ToPhoneNumber: "+17609579111",
			TwiML:         `<?xml version="1.0" encoding="UTF-8"?><Response><Say>Hello</Say></Response>`,
		},
	})

	require.NoError(t, err)
	assert.Equal(t, "voice-call-test", resp.CommRequestID)
	assert.Equal(t, "+17609579111", captured.Payload.ToPhoneNumber)
	assert.Equal(t, `<?xml version="1.0" encoding="UTF-8"?><Response><Say>Hello</Say></Response>`, captured.Payload.TwiML)
	assert.Empty(t, captured.Payload.Message)
}

func TestVoiceCallRequest_MarshalsTwiMLPayload(t *testing.T) {
	req := VoiceCallRequest{
		CallbackURL: "https://example.com/callback",
		Payload: VoiceCallPayload{
			ToPhoneNumber: "+18024712700",
			TwiML:         `<?xml version="1.0" encoding="UTF-8"?><Response><Say>Hello</Say></Response>`,
		},
		Metadata: map[string]any{
			"order_number": "1234-1234-1234",
		},
	}

	raw, err := json.Marshal(req)
	require.NoError(t, err)

	var payload map[string]any
	require.NoError(t, json.Unmarshal(raw, &payload))

	voicePayload := payload["payload"].(map[string]any)
	assert.Equal(t, "+18024712700", voicePayload["to_phone_number"])
	assert.Equal(t, req.Payload.TwiML, voicePayload["twiml"])
	assert.NotContains(t, voicePayload, "message")
}

func TestVoiceMailPayload_CallerIDAndTwilioParamsSerialization(t *testing.T) {
	t.Run("omitted caller_id and twilio_params are absent from payload", func(t *testing.T) {
		raw, err := json.Marshal(VoiceMailRequest{
			Payload: VoiceMailPayload{
				ToPhoneNumber: "+18024712700",
				Message:       "hello",
			},
		})
		require.NoError(t, err)

		var body map[string]any
		require.NoError(t, json.Unmarshal(raw, &body))
		payload := body["payload"].(map[string]any)
		assert.NotContains(t, payload, "caller_id")
		assert.NotContains(t, payload, "twilio_params")
	})

	t.Run("set caller_id and twilio_params are present in payload", func(t *testing.T) {
		raw, err := json.Marshal(VoiceMailRequest{
			Payload: VoiceMailPayload{
				ToPhoneNumber: "+18024712700",
				Message:       "hello",
				CallerID:      "+18005551234",
				TwilioParams:  map[string]any{"Timeout": 30},
			},
		})
		require.NoError(t, err)

		var body map[string]any
		require.NoError(t, json.Unmarshal(raw, &body))
		payload := body["payload"].(map[string]any)
		assert.Equal(t, "+18005551234", payload["caller_id"])
		twilioParams := payload["twilio_params"].(map[string]any)
		assert.Equal(t, float64(30), twilioParams["Timeout"])
	})
}

func TestVoiceCallPayload_CallerIDAndTwilioParamsSerialization(t *testing.T) {
	t.Run("omitted caller_id and twilio_params are absent from payload", func(t *testing.T) {
		raw, err := json.Marshal(VoiceCallRequest{
			Payload: VoiceCallPayload{
				ToPhoneNumber: "+18024712700",
				Message:       "hello",
			},
		})
		require.NoError(t, err)

		var body map[string]any
		require.NoError(t, json.Unmarshal(raw, &body))
		payload := body["payload"].(map[string]any)
		assert.NotContains(t, payload, "caller_id")
		assert.NotContains(t, payload, "twilio_params")
	})

	t.Run("set caller_id and twilio_params are present in payload", func(t *testing.T) {
		raw, err := json.Marshal(VoiceCallRequest{
			Payload: VoiceCallPayload{
				ToPhoneNumber: "+18024712700",
				Message:       "hello",
				CallerID:      "+18005551234",
				TwilioParams:  map[string]any{"Timeout": 45},
			},
		})
		require.NoError(t, err)

		var body map[string]any
		require.NoError(t, json.Unmarshal(raw, &body))
		payload := body["payload"].(map[string]any)
		assert.Equal(t, "+18005551234", payload["caller_id"])
		twilioParams := payload["twilio_params"].(map[string]any)
		assert.Equal(t, float64(45), twilioParams["Timeout"])
	})
}

func TestSendEmail_ValidationErrors(t *testing.T) {
	client := NewClient(baseURL, serviceName, serviceApiKey)
	ctx := context.Background()

	tests := []struct {
		name        string
		request     *EmailRequest
		expectError bool
	}{
		{
			name: "missing recipients",
			request: &EmailRequest{
				CallbackURL: "https://example.com/callback",
				Payload: EmailPayload{
					To:      []EmailRecipient{},
					Subject: "Test",
					Text:    "Test message",
				},
			},
			expectError: true,
		},
		{
			name: "missing subject",
			request: &EmailRequest{
				CallbackURL: "https://example.com/callback",
				Payload: EmailPayload{
					To: []EmailRecipient{
						{Email: "test@example.com", Type: "to"},
					},
					Subject: "",
					Text:    "Test message",
				},
			},
			expectError: true,
		},
		{
			name: "missing content",
			request: &EmailRequest{
				CallbackURL: "https://example.com/callback",
				Payload: EmailPayload{
					To: []EmailRecipient{
						{Email: "test@example.com", Type: "to"},
					},
					Subject: "Test",
					Text:    "",
					HTML:    "",
				},
			},
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := client.SendEmail(ctx, tt.request)
			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestSendFax_ValidationErrors(t *testing.T) {
	client := NewClient(baseURL, serviceName, serviceApiKey)
	ctx := context.Background()

	tests := []struct {
		name        string
		request     *FaxRequest
		expectError bool
	}{
		{
			name: "missing fax number",
			request: &FaxRequest{
				CallbackURL: "https://example.com/callback",
				Payload: FaxPayload{
					ToFaxNumber: "",
					FileURL:     "s3://bucket/file.pdf",
				},
			},
			expectError: true,
		},
		{
			name: "missing file URL",
			request: &FaxRequest{
				CallbackURL: "https://example.com/callback",
				Payload: FaxPayload{
					ToFaxNumber: "+1234567890",
					FileURL:     "",
				},
				Metadata: map[string]any{
					"order_number": "1234-1234-1234",
				},
			},
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := client.SendFax(ctx, tt.request)
			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestGetPresignedURL_ValidationErrors(t *testing.T) {
	client := NewClient(baseURL, serviceName, serviceApiKey)
	ctx := context.Background()

	tests := []struct {
		name          string
		fileExtension string
		contentType   string
		expectError   bool
	}{
		{
			name:          "missing file extension",
			fileExtension: "",
			contentType:   "application/pdf",
			expectError:   true,
		},
		{
			name:          "missing content type",
			fileExtension: "pdf",
			contentType:   "",
			expectError:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := client.GetPresignedURL(ctx, tt.fileExtension, tt.contentType)
			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestError(t *testing.T) {
	t.Run("simple error", func(t *testing.T) {
		err := NewError("test error")
		assert.Equal(t, "test error", err.Error())
		assert.Nil(t, err.Unwrap())
	})

	t.Run("wrapped error", func(t *testing.T) {
		originalErr := NewError("original")
		wrappedErr := WrapError(originalErr, "wrapped")
		assert.Contains(t, wrappedErr.Error(), "wrapped")
		assert.Contains(t, wrappedErr.Error(), "original")
		assert.NotNil(t, wrappedErr.Unwrap())
	})
}

func TestRequests_IdempotencyKeySerialization(t *testing.T) {
	requests := map[string]func(key string) any{
		"sms":        func(k string) any { return SMSRequest{IdempotencyKey: k} },
		"voice_mail": func(k string) any { return VoiceMailRequest{IdempotencyKey: k} },
		"voice_call": func(k string) any { return VoiceCallRequest{IdempotencyKey: k} },
		"email":      func(k string) any { return EmailRequest{IdempotencyKey: k} },
		"fax":        func(k string) any { return FaxRequest{IdempotencyKey: k} },
	}

	for name, build := range requests {
		t.Run(name+" omits empty key", func(t *testing.T) {
			raw, err := json.Marshal(build(""))
			require.NoError(t, err)
			assert.NotContains(t, string(raw), "idempotency_key")
		})

		t.Run(name+" sends key at top level", func(t *testing.T) {
			raw, err := json.Marshal(build("order-123-attempt-1"))
			require.NoError(t, err)
			var body map[string]any
			require.NoError(t, json.Unmarshal(raw, &body))
			assert.Equal(t, "order-123-attempt-1", body["idempotency_key"])
		})
	}
}

func TestSendEmailWithUploadedBody(t *testing.T) {
	var uploaded map[string]any
	var uploadContentType string
	var sent map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/upload/presigned-url":
			assert.Equal(t, "json", r.URL.Query().Get("file_extension"))
			assert.Equal(t, "application/json", r.URL.Query().Get("content_type"))
			_, _ = w.Write([]byte(`{"upload_url":"http://` + r.Host + `/put","file_url":"s3://bucket/email-upload/u1.json"}`))
		case r.Method == http.MethodPut && r.URL.Path == "/put":
			uploadContentType = r.Header.Get("Content-Type")
			require.NoError(t, json.NewDecoder(r.Body).Decode(&uploaded))
		case r.Method == http.MethodPost && r.URL.Path == "/send/email":
			require.NoError(t, json.NewDecoder(r.Body).Decode(&sent))
			_, _ = w.Write([]byte(`{"status":"QUEUED","comm_request_id":"email-1","type":"email"}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	request := &EmailRequest{
		Payload: EmailPayload{
			To:          []EmailRecipient{{Email: "test@example.com", Type: "to"}},
			Subject:     "Big email",
			HTML:        "<p>big</p>",
			Text:        "big",
			Attachments: []EmailAttachment{{Type: "application/pdf", Name: "a.pdf", Content: "QQ=="}},
			MergeVars:   []map[string]any{{"rcpt": "test@example.com"}},
		},
	}
	resp, err := NewClient(server.URL, serviceName, serviceApiKey).SendEmailWithUploadedBody(context.Background(), request)
	require.NoError(t, err)
	assert.Equal(t, "email-1", resp.CommRequestID)

	assert.Equal(t, "application/json", uploadContentType)
	assert.Equal(t, "<p>big</p>", uploaded["html"])
	assert.Equal(t, "big", uploaded["text"])
	assert.Len(t, uploaded["attachments"], 1)
	assert.Len(t, uploaded["merge_vars"], 1)

	payload := sent["payload"].(map[string]any)
	assert.Equal(t, "s3://bucket/email-upload/u1.json", payload["body_file_url"])
	assert.Equal(t, "", payload["html"])
	assert.Equal(t, "", payload["text"])
	assert.NotContains(t, payload, "attachments")
	assert.NotContains(t, payload, "merge_vars")
	assert.Equal(t, "Big email", payload["subject"])

	// The caller's request keeps its body.
	assert.Equal(t, "<p>big</p>", request.Payload.HTML)
	assert.Empty(t, request.Payload.BodyFileURL)
}

func TestSendEmailWithUploadedBody_BadRequestUploadsNothing(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
	}))
	defer server.Close()
	client := NewClient(server.URL, serviceName, serviceApiKey)

	for name, payload := range map[string]EmailPayload{
		"no recipient": {Subject: "s", HTML: "<p>x</p>"},
		"no subject":   {To: []EmailRecipient{{Email: "test@example.com"}}, HTML: "<p>x</p>"},
		"no body":      {To: []EmailRecipient{{Email: "test@example.com"}}, Subject: "s"},
	} {
		_, err := client.SendEmailWithUploadedBody(context.Background(), &EmailRequest{Payload: payload})
		assert.Error(t, err, name)
	}
}

func TestSendEmailWithUploadedBody_StalledUploadTimesOut(t *testing.T) {
	defer func(old time.Duration) { uploadTimeout = old }(uploadTimeout)
	uploadTimeout = 100 * time.Millisecond

	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/upload/presigned-url":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"upload_url":"http://` + r.Host + `/put","file_url":"s3://bucket/email-upload/u1.json"}`))
		case r.Method == http.MethodPut && r.URL.Path == "/put":
			<-release // S3 never answers
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()
	defer close(release)

	request := &EmailRequest{Payload: EmailPayload{
		To: []EmailRecipient{{Email: "test@example.com", Type: "to"}}, Subject: "Big email", HTML: "<p>big</p>",
	}}
	start := time.Now()
	_, err := NewClient(server.URL, serviceName, serviceApiKey).SendEmailWithUploadedBody(context.Background(), request)
	require.Error(t, err)
	assert.Less(t, time.Since(start), 5*time.Second)
}

func TestEmailPayload_BodyFileURLOmittedWhenEmpty(t *testing.T) {
	b, err := json.Marshal(EmailPayload{HTML: "<p>x</p>"})
	require.NoError(t, err)
	assert.NotContains(t, string(b), "body_file_url")
}
