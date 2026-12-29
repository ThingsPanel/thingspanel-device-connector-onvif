#!/usr/bin/env python3
"""Verify anonymous OCI pull, platform config digests and source revision."""
import argparse
import hashlib
import json
import time

import requests

parser = argparse.ArgumentParser()
parser.add_argument('--tag', default='0.1.0')
parser.add_argument('--revision', required=True)
parser.add_argument('--out', required=True)
parser.add_argument('--require-agent-compatible', action='store_true')
args = parser.parse_args()
repository = 'thingspanel/thingspanel-device-connector-onvif'
base = 'https://ghcr.io/v2/' + repository
def request(url, **kwargs):
    for attempt in range(3):
        try:
            response = requests.get(url, timeout=25, allow_redirects=False, **kwargs)
            if response.status_code < 500 or attempt == 2:
                return response
        except requests.RequestException as error:
            if attempt == 2:
                raise SystemExit('registry metadata request failed: ' + type(error).__name__)
        time.sleep((attempt + 1) / 2)


response = request('https://ghcr.io/token', params={'scope': 'repository:' + repository + ':pull'})
response.raise_for_status()
headers = {
    'Authorization': 'Bearer ' + response.json()['token'],
    'Accept': 'application/vnd.oci.image.index.v1+json, application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.list.v2+json, application/vnd.docker.distribution.manifest.v2+json',
}


def fetch(path, blob=False):
    result = request(base + path, headers=headers)
    if blob and result.status_code in (301, 302, 303, 307, 308):
        location = result.headers['Location']
        if not location.startswith('https://'):
            raise SystemExit('non-HTTPS blob redirect')
        # Registry auth is never forwarded to blob-storage redirects.
        result = request(location)
    result.raise_for_status()
    if len(result.content) > 2**21:
        raise SystemExit('registry response exceeds metadata limit')
    return result


response = fetch('/manifests/' + args.tag)
digest = response.headers.get('Docker-Content-Digest')
if digest != 'sha256:' + hashlib.sha256(response.content).hexdigest():
    raise SystemExit('index digest mismatch')
annotations = response.json().get('annotations', {})
result = {'image': 'ghcr.io/' + repository + '@' + digest, 'digest': digest, 'revision': args.revision, 'anonymous_pull': True, 'platforms': []}
for entry in response.json().get('manifests', []):
    platform = entry.get('platform', {})
    if platform.get('os') != 'linux' or platform.get('architecture') not in ('amd64', 'arm64'):
        continue
    manifest_response = fetch('/manifests/' + entry['digest'])
    if 'sha256:' + hashlib.sha256(manifest_response.content).hexdigest() != entry['digest']:
        raise SystemExit('platform manifest digest mismatch')
    config_digest = manifest_response.json()['config']['digest']
    config_response = fetch('/blobs/' + config_digest, True)
    if 'sha256:' + hashlib.sha256(config_response.content).hexdigest() != config_digest:
        raise SystemExit('config digest mismatch')
    config = config_response.json()['config']
    labels = config.get('Labels', {})
    if annotations.get('org.opencontainers.image.revision', labels.get('org.opencontainers.image.revision')) != args.revision:
        raise SystemExit('source revision does not match final source')
    if args.require_agent_compatible and labels:
        raise SystemExit('image config labels violate current Agent preparation contract')
    if config.get('User') != '10001:10001' or config.get('Entrypoint') != ['/app']:
        raise SystemExit('container runtime contract mismatch')
    result['platforms'].append({'os': 'linux', 'architecture': platform['architecture'], 'manifest_digest': entry['digest'], 'image_id': config_digest, 'user': config['User'], 'entrypoint': config['Entrypoint'], 'license': annotations.get('org.opencontainers.image.licenses', labels.get('org.opencontainers.image.licenses')), 'metadata_location': 'oci-index-annotations' if annotations.get('org.opencontainers.image.revision') else 'image-config-labels', 'config_labels': labels})
if sorted(item['architecture'] for item in result['platforms']) != ['amd64', 'arm64']:
    raise SystemExit('expected amd64 and arm64 images')
with open(args.out, 'w') as output:
    json.dump(result, output, indent=2)
    output.write('\n')
print(json.dumps(result))
