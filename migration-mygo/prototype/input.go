package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"
)

// readerInput is a read-only snapshot. Selecting extracted text never mutates
// Content or FullContent, and neither renderer writes back to the store.
type readerInput struct {
	Content        string `json:"content"`
	FullContent    string `json:"full_content"`
	ArticleURL     string `json:"article_url"`
	UseFullContent bool   `json:"use_full_content"`
}

func (in readerInput) source() (string, string) {
	if in.UseFullContent && strings.TrimSpace(in.FullContent) != "" {
		return in.FullContent, "full_content"
	}
	return in.Content, "content"
}

func (in readerInput) baseURL() string {
	u, err := url.Parse(strings.TrimSpace(in.ArticleURL))
	if err != nil || u.User != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	u.Fragment, u.RawFragment = "", ""
	return u.String()
}

// baseArgument keeps the embedded fixture helpers convenient while allowing
// the live reader to pass an explicit (possibly unavailable) article base.
func baseArgument(bases []string) string {
	if len(bases) > 0 {
		return bases[0]
	}
	return sampleBaseURL
}

func validateReaderInput(in readerInput) error {
	if in.baseURL() == "" {
		return fmt.Errorf("article_url must be an absolute HTTP(S) URL without credentials")
	}
	return nil
}

// Explicit files only: no discovery of user databases or application settings.
func loadReaderInput(filename string) (readerInput, error) {
	f, err := os.Open(filename)
	if err != nil {
		return readerInput{}, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, (16<<20)+1))
	if err != nil {
		return readerInput{}, err
	}
	if len(data) > 16<<20 {
		return readerInput{}, fmt.Errorf("article JSON exceeds 16 MiB")
	}
	var in readerInput
	if err := json.Unmarshal(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}), &in); err != nil {
		return readerInput{}, err
	}
	return in, validateReaderInput(in)
}
