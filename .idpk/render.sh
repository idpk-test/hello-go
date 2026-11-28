#!/usr/bin/env bash
# Writes the App this repository deploys to one environment, from app.yaml
# and the image the CI built: render.sh <namespace> <image@sha256:...>
# Prints the manifest on stdout. Needs yq (preinstalled on GitHub runners).
set -euo pipefail

namespace=$1 image=$2
app_yaml="$(dirname "$0")/../app.yaml"
case "$image" in *@sha256:*) ;; *) echo "the image must be pinned by digest: $image" >&2; exit 1 ;; esac

NAMESPACE=$namespace IMAGE=$image yq eval '
  {
    "apiVersion": "platform.idplatformkit.io/v1alpha1",
    "kind": "App",
    "metadata": {"name": .name, "namespace": strenv(NAMESPACE)},
    "spec": (del(.name) | .images.app = strenv(IMAGE))
  } | ... comments = ""' "$app_yaml"
