// Copyright © 2026 Kube logging authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//    http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package v1beta1

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

var (
	defaultImageRegistry string

	registryHostRegexp = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]*[a-zA-Z0-9])?(\.[a-zA-Z0-9]([a-zA-Z0-9-]*[a-zA-Z0-9])?)*(:[0-9]+)?$`)
	registryPathRegexp = regexp.MustCompile(`^[a-z0-9]+((\.|_|__|-+)[a-z0-9]+)*$`)
)

// SetDefaultImageRegistry sets the registry used for the default images of the components the
// operator deploys, for example to pull them from a private mirror. It only applies where a
// resource doesn't set the image repository itself. An empty registry keeps the default images.
// It returns an error and keeps the previous registry if the registry isn't valid.
func SetDefaultImageRegistry(registry string) error {
	registry, err := normalizeImageRegistry(registry)
	if err != nil {
		return err
	}
	defaultImageRegistry = registry
	return nil
}

// normalizeImageRegistry checks that the registry can be put in front of an image path and
// returns it without a trailing slash. The registry is a host, optionally with a port, followed
// by optional path components, like mirror.example.com or harbor.example.com:5000/proxy.
// The host has to contain a dot or a port, or be localhost, otherwise container runtimes would
// read it as a Docker Hub namespace.
func normalizeImageRegistry(registry string) (string, error) {
	if registry == "" {
		return "", nil
	}
	if strings.ContainsFunc(registry, unicode.IsSpace) {
		return "", fmt.Errorf("invalid image registry %q: must not contain whitespace", registry)
	}
	if strings.Contains(registry, "://") {
		return "", fmt.Errorf("invalid image registry %q: must not contain a scheme, use the host only, like mirror.example.com", registry)
	}
	normalized := strings.TrimSuffix(registry, "/")
	parts := strings.Split(normalized, "/")
	host := parts[0]
	isRegistryHost := strings.ContainsAny(host, ".:") || host == "localhost"
	if !registryHostRegexp.MatchString(host) || !isRegistryHost {
		return "", fmt.Errorf("invalid image registry %q: %q is not a registry host, it needs a dot or a port, like mirror.example.com or harbor:5000", registry, host)
	}
	for _, part := range parts[1:] {
		if part == "" {
			return "", fmt.Errorf("invalid image registry %q: must not contain empty path components", registry)
		}
		if !registryPathRegexp.MatchString(part) {
			return "", fmt.Errorf("invalid image registry %q: invalid path component %q", registry, part)
		}
	}
	return normalized, nil
}

// ReplaceImageRegistry replaces the registry of the image with the given one. An image without
// a registry, like fluent/fluent-bit, gets the registry added in front. An empty registry returns
// the image unchanged.
func ReplaceImageRegistry(registry, image string) string {
	registry = strings.TrimSuffix(registry, "/")
	if registry == "" {
		return image
	}
	if host, rest, found := strings.Cut(image, "/"); found && (strings.ContainsAny(host, ".:") || host == "localhost") {
		image = rest
	}
	return registry + "/" + image
}

func defaultImageRepository(repository string) string {
	return ReplaceImageRegistry(defaultImageRegistry, repository)
}
