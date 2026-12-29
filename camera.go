package main

import (
	"context"
	"sort"
	"time"
)

func inspectCamera(ctx context.Context, cfg map[string]any, s *cameraSession) (map[string]any, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	data := map[string]any{"online": false, "observed_at": time.Now().UTC().Format(time.RFC3339Nano), "motion_supported": false, "connection_error": false, "media_error": false, "event_error": false}
	if value(cfg, "mode") == "rtsp" {
		if e := ProbeRTSP(ctx, value(cfg, "rtsp_uri"), credential(cfg, "username"), credential(cfg, "password")); e != nil {
			return nil, e
		}
		data["online"] = true
		data["mode"] = "rtsp"
		data["main_stream_uri"] = publicURI(value(cfg, "rtsp_uri"))
		if sub := value(cfg, "sub_rtsp_uri"); sub != "" {
			data["sub_stream_uri"] = publicURI(sub)
		}
		return data, nil
	}
	var c *ONVIFClient
	var e error
	if s != nil {
		c = s.client
	}
	if c == nil {
		c, e = NewONVIFClient(value(cfg, "endpoint"), credential(cfg, "username"), credential(cfg, "password"))
		if e != nil {
			return nil, e
		}
		if s != nil {
			s.client = c
		}
	}
	info, e := c.DeviceInformation(ctx)
	if e != nil {
		return nil, e
	}
	data["online"] = true
	data["mode"] = "onvif"
	data["manufacturer"] = info.Manufacturer
	data["model"] = info.Model
	data["firmware"] = info.FirmwareVersion
	data["serial_number"] = info.SerialNumber
	endpoints, e := c.Services(ctx)
	if e != nil {
		data["media_error"] = true
		return data, nil
	}
	profiles, e := c.Profiles(ctx, endpoints.Media)
	if e != nil {
		data["media_error"] = true
	} else {
		sort.SliceStable(profiles, func(i, j int) bool {
			return profiles[i].Width*profiles[i].Height > profiles[j].Width*profiles[j].Height
		})
		main, sub := value(cfg, "main_profile"), value(cfg, "sub_profile")
		if main == "" && len(profiles) > 0 {
			main = profiles[0].Token
		}
		if sub == "" && len(profiles) > 1 {
			sub = profiles[len(profiles)-1].Token
		}
		tokens := []string{}
		for _, p := range profiles {
			tokens = append(tokens, p.Token)
		}
		data["profiles"] = tokens
		for key, token := range map[string]string{"main_stream_uri": main, "sub_stream_uri": sub} {
			if token == "" {
				continue
			}
			uri, e := c.StreamURI(ctx, endpoints.Media, token)
			if e != nil {
				data["media_error"] = true
				continue
			}
			data[key] = publicURI(uri)
		}
	}
	if !flag(cfg, "events_enabled") || s == nil || endpoints.Events == "" {
		return data, nil
	}
	// Report every received transition with camera timestamp; never invent a reset.
	if s.subscription == nil {
		s.subscription, e = c.CreateSubscription(ctx, endpoints.Events)
		if e != nil {
			data["event_error"] = true
			return data, nil
		}
	}
	if !s.subscription.Expires.After(time.Now().Add(20 * time.Second)) {
		if e = s.subscription.Renew(ctx); e != nil {
			_ = s.subscription.Unsubscribe(ctx)
			s.subscription = nil
			data["event_error"] = true
			return data, nil
		}
	}
	events, e := s.subscription.Pull(ctx)
	if e != nil {
		_ = s.subscription.Unsubscribe(ctx)
		s.subscription = nil
		data["event_error"] = true
		return data, nil
	}
	data["motion_supported"] = true
	out := []map[string]any{}
	for _, event := range events {
		out = append(out, map[string]any{"active": event.Value, "camera_time": event.Time.UTC().Format(time.RFC3339Nano), "topic": event.Topic, "operation": event.Operation})
		data["motion"] = event.Value
		data["motion_time"] = event.Time.UTC().Format(time.RFC3339Nano)
	}
	if len(out) > 0 {
		data["motion_events"] = out
	}
	return data, nil
}
