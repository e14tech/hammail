package rig

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// XMLRPC talks to a flrig-compatible XML-RPC rig control server.
type XMLRPC struct {
	endpoint string
	client   *http.Client
}

// OpenXMLRPC returns a client for an XML-RPC endpoint URL.
// A URL without a path uses /RPC2.
func OpenXMLRPC(endpoint string) *XMLRPC {
	return &XMLRPC{
		endpoint: normalizeXMLRPCEndpoint(endpoint),
		client:   &http.Client{Timeout: 5 * time.Second},
	}
}

func (x *XMLRPC) SetFrequencyHz(ctx context.Context, hz int64) error {
	if hz <= 0 {
		return fmt.Errorf("frequency must be positive")
	}
	_, err := x.call(ctx, "rig.set_vfo", xmlDouble(float64(hz)))
	return err
}

func (x *XMLRPC) GetFrequencyHz(ctx context.Context) (int64, error) {
	val, err := x.call(ctx, "rig.get_vfo")
	if err != nil {
		return 0, err
	}
	hz, err := strconv.ParseFloat(strings.TrimSpace(val), 64)
	if err != nil {
		return 0, fmt.Errorf("xmlrpc frequency %q: %w", val, err)
	}
	return int64(hz + 0.5), nil
}

func (x *XMLRPC) SetPTT(ctx context.Context, on bool) error {
	v := 0
	if on {
		v = 1
	}
	_, err := x.call(ctx, "rig.set_ptt", xmlInt(v))
	return err
}

func (x *XMLRPC) Close() error { return nil }

func (x *XMLRPC) call(ctx context.Context, method string, params ...string) (string, error) {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0"?>`)
	b.WriteString(`<methodCall><methodName>`)
	xml.EscapeText(&b, []byte(method))
	b.WriteString(`</methodName><params>`)
	for _, p := range params {
		b.WriteString(`<param><value>`)
		b.WriteString(p)
		b.WriteString(`</value></param>`)
	}
	b.WriteString(`</params></methodCall>`)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, x.endpoint, strings.NewReader(b.String()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "text/xml")

	resp, err := x.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("xmlrpc %s: %w", method, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", fmt.Errorf("xmlrpc read: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("xmlrpc HTTP %s", resp.Status)
	}
	return parseXMLRPCResponse(body)
}

func xmlDouble(v float64) string {
	return fmt.Sprintf("<double>%s</double>", strconv.FormatFloat(v, 'f', -1, 64))
}

func xmlInt(v int) string {
	return fmt.Sprintf("<i4>%d</i4>", v)
}

func normalizeXMLRPCEndpoint(endpoint string) string {
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" {
		endpoint = DefaultXMLRPCAddress
	}
	if !strings.Contains(endpoint, "://") {
		endpoint = "http://" + endpoint
	}
	u, err := url.Parse(endpoint)
	if err != nil {
		return endpoint
	}
	if u.Path == "" || u.Path == "/" {
		u.Path = "/RPC2"
	}
	return u.String()
}

type xmlrpcResponse struct {
	Params []struct {
		Value xmlrpcValue `xml:"value"`
	} `xml:"params>param"`
	Fault *struct {
		Value xmlrpcValue `xml:"value"`
	} `xml:"fault"`
}

type xmlrpcValue struct {
	String string `xml:"string"`
	Int    string `xml:"i4"`
	Int2   string `xml:"int"`
	Double string `xml:"double"`
	Raw    string `xml:",chardata"`
}

func (v xmlrpcValue) text() string {
	switch {
	case strings.TrimSpace(v.String) != "":
		return strings.TrimSpace(v.String)
	case strings.TrimSpace(v.Double) != "":
		return strings.TrimSpace(v.Double)
	case strings.TrimSpace(v.Int) != "":
		return strings.TrimSpace(v.Int)
	case strings.TrimSpace(v.Int2) != "":
		return strings.TrimSpace(v.Int2)
	default:
		return strings.TrimSpace(v.Raw)
	}
}

func parseXMLRPCResponse(body []byte) (string, error) {
	var resp xmlrpcResponse
	dec := xml.NewDecoder(bytes.NewReader(body))
	if err := dec.Decode(&resp); err != nil {
		return "", fmt.Errorf("xmlrpc decode: %w", err)
	}
	if resp.Fault != nil {
		msg := resp.Fault.Value.text()
		if msg == "" {
			msg = "fault"
		}
		return "", fmt.Errorf("xmlrpc fault: %s", msg)
	}
	if len(resp.Params) == 0 {
		return "", nil
	}
	return resp.Params[0].Value.text(), nil
}
