package api

import (
	"encoding/base64"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"strings"
)

// previewAlertEmail reads text parts of a user-selected message without loading
// remote images, following links, or processing attachments.
func previewAlertEmail(raw string) ([]alertJobLink, error) {
	message, err := mail.ReadMessage(strings.NewReader(raw))
	if err != nil {
		return nil, err
	}
	found := []alertJobLink{}
	seen := map[string]bool{}
	parts := 0
	var readPart func(string, string, string, io.Reader, int) error
	readPart = func(contentType, transfer, disposition string, body io.Reader, depth int) error {
		parts++
		if depth > 8 || parts > 50 {
			return errors.New("email has too many parts")
		}
		if kind, _, _ := mime.ParseMediaType(disposition); kind == "attachment" {
			return nil
		}
		kind, options, err := mime.ParseMediaType(contentType)
		if contentType == "" {
			kind, err = "text/plain", nil
		}
		if err != nil {
			return err
		}
		switch strings.ToLower(strings.TrimSpace(transfer)) {
		case "base64":
			body = base64.NewDecoder(base64.StdEncoding, body)
		case "quoted-printable":
			body = quotedprintable.NewReader(body)
		}
		if strings.HasPrefix(kind, "multipart/") {
			reader := multipart.NewReader(body, options["boundary"])
			for {
				part, err := reader.NextRawPart()
				if err == io.EOF {
					return nil
				}
				if err != nil {
					return err
				}
				err = readPart(part.Header.Get("Content-Type"), part.Header.Get("Content-Transfer-Encoding"),
					part.Header.Get("Content-Disposition"), part, depth+1)
				part.Close()
				if err != nil {
					return err
				}
			}
		}
		if kind != "text/plain" && kind != "text/html" {
			return nil
		}
		content, err := io.ReadAll(io.LimitReader(body, maxBody))
		if err != nil {
			return err
		}
		var links []alertJobLink
		if kind == "text/html" {
			links = previewAlertLinks("", string(content))
		} else {
			links = previewAlertLinks(string(content), "")
		}
		for _, link := range links {
			if !seen[link.ListingURL] && len(found) < 50 {
				seen[link.ListingURL] = true
				found = append(found, link)
			}
		}
		return nil
	}
	err = readPart(message.Header.Get("Content-Type"), message.Header.Get("Content-Transfer-Encoding"),
		message.Header.Get("Content-Disposition"), message.Body, 0)
	return found, err
}
