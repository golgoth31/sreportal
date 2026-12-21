package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInjectAuthBlock_WhenAbsent_AppendsBlock(t *testing.T) {
	input := "kubernetesClusterDomain: cluster.local\n"

	got := injectAuthBlock(input)

	assert.Contains(t, got, "auth:\n")
	assert.Contains(t, got, "  enabled: false\n")
	assert.Contains(t, got, "  secretRef: \"\"\n")
	assert.Contains(t, got, "  secretKey: \"\"\n")
	assert.True(t, len(got) > len(input))
}

func TestInjectAuthBlock_WhenAlreadyPresent_ReturnsUnchanged(t *testing.T) {
	input := "kubernetesClusterDomain: cluster.local\nauth:\n  enabled: true\n"

	got := injectAuthBlock(input)

	assert.Equal(t, input, got)
}

func TestInjectAuthBlock_WhenAuthAtStart_ReturnsUnchanged(t *testing.T) {
	input := "auth:\n  enabled: false\n"

	got := injectAuthBlock(input)

	assert.Equal(t, input, got)
}

func TestInjectAuthBlock_WhenNoTrailingNewline_AddsNewlineBeforeBlock(t *testing.T) {
	input := "foo: bar"

	got := injectAuthBlock(input)

	assert.Contains(t, got, "foo: bar\nauth:\n")
}

func TestMakeHeaderAPIKeyConditional_WhenBlockPresent_ReplacesWithConditional(t *testing.T) {
	input := `        - name: POD_NAMESPACE
          valueFrom:
            fieldRef:
              fieldPath: metadata.namespace
        - name: HEADER_API_KEY
          valueFrom:
            secretKeyRef:
              key: HEADER_API_KEY
              name: secret
        - name: KUBERNETES_CLUSTER_DOMAIN
`

	got := makeHeaderAPIKeyConditional(input)

	assert.NotContains(t, got, "name: secret")
	assert.Contains(t, got, "{{- if .Values.auth.enabled }}")
	assert.Contains(t, got, "{{ .Values.auth.secretRef | quote }}")
	assert.Contains(t, got, "{{ .Values.auth.secretKey | quote }}")
	assert.Contains(t, got, "{{- end }}")
	// Surrounding env vars are preserved
	assert.Contains(t, got, "POD_NAMESPACE")
	assert.Contains(t, got, "KUBERNETES_CLUSTER_DOMAIN")
}

func TestMakeHeaderAPIKeyConditional_WhenBlockAbsent_ReturnsUnchanged(t *testing.T) {
	input := `        - name: POD_NAMESPACE
          valueFrom:
            fieldRef:
              fieldPath: metadata.namespace
`

	got := makeHeaderAPIKeyConditional(input)

	assert.Equal(t, input, got)
}

func TestMakeHeaderAPIKeyConditional_WhenAlreadyPatched_ReturnsUnchanged(t *testing.T) {
	input := `        {{- if .Values.auth.enabled }}
        - name: HEADER_API_KEY
          valueFrom:
            secretKeyRef:
              key: {{ .Values.auth.secretKey | quote }}
              name: {{ .Values.auth.secretRef | quote }}
        {{- end }}
`

	got := makeHeaderAPIKeyConditional(input)

	assert.Equal(t, input, got)
}

func TestInjectExtraVolumesBlock_WhenAbsent_AppendsBlock(t *testing.T) {
	input := "auth:\n  enabled: false\n"

	got := injectExtraVolumesBlock(input)

	assert.Contains(t, got, "extraVolumes: []")
	assert.Contains(t, got, "extraVolumeMounts: []")
	assert.True(t, len(got) > len(input))
}

func TestInjectExtraVolumesBlock_WhenAlreadyPresent_ReturnsUnchanged(t *testing.T) {
	input := "auth:\n  enabled: false\nextraVolumes: []\n"

	got := injectExtraVolumesBlock(input)

	assert.Equal(t, input, got)
}

func TestInjectExtraVolumes_WhenBlockPresent_InjectsDirectives(t *testing.T) {
	input := `        volumeMounts:
        - mountPath: /tmp/k8s-webhook-server/serving-certs
          name: webhook-certs
          readOnly: true
        - mountPath: /etc/sreportal
          name: operator-config
          readOnly: true
      nodeSelector: {}
      volumes:
      - name: webhook-certs
        secret:
          secretName: webhook-server-cert
      - configMap:
          items:
          - key: config.yaml
            path: config.yaml
          name: {{ include "helm.fullname" . }}-config
        name: operator-config
`

	got := injectExtraVolumes(input)

	assert.Contains(t, got, "{{- with .Values.extraVolumeMounts }}")
	assert.Contains(t, got, "{{- with .Values.extraVolumes }}")
}

func TestInjectExtraVolumes_WhenAlreadyPatched_ReturnsUnchanged(t *testing.T) {
	input := `        {{- with .Values.extraVolumeMounts }}
        {{- toYaml . | nindent 8 }}
        {{- end }}
      {{- with .Values.extraVolumes }}
      {{- toYaml . | nindent 6 }}
      {{- end }}
`

	got := injectExtraVolumes(input)

	assert.Equal(t, input, got)
}

func TestDedupeSelectorLabels_WhenDeploymentHasLiteralLabels_RemovesThem(t *testing.T) {
	input := `apiVersion: apps/v1
kind: Deployment
metadata:
  name: {{ include "helm.fullname" . }}-controller-manager
  labels:
    control-plane: controller-manager
  {{- include "helm.labels" . | nindent 4 }}
spec:
  selector:
    matchLabels:
      app.kubernetes.io/name: sreportal
      control-plane: controller-manager
    {{- include "helm.selectorLabels" . | nindent 6 }}
  template:
    metadata:
      labels:
        app.kubernetes.io/name: sreportal
        control-plane: controller-manager
      {{- include "helm.selectorLabels" . | nindent 8 }}
`

	want := `apiVersion: apps/v1
kind: Deployment
metadata:
  name: {{ include "helm.fullname" . }}-controller-manager
  labels:
    control-plane: controller-manager
  {{- include "helm.labels" . | nindent 4 }}
spec:
  selector:
    matchLabels:
      control-plane: controller-manager
    {{- include "helm.selectorLabels" . | nindent 6 }}
  template:
    metadata:
      labels:
        control-plane: controller-manager
      {{- include "helm.selectorLabels" . | nindent 8 }}
`

	got := dedupeSelectorLabels(input)

	assert.Equal(t, want, got)
}

func TestDedupeSelectorLabels_WhenServiceHasLiteralLabels_RemovesThem(t *testing.T) {
	input := `apiVersion: v1
kind: Service
metadata:
  name: {{ include "helm.fullname" . }}-metrics-service
spec:
  selector:
    app.kubernetes.io/name: sreportal
    control-plane: controller-manager
    {{- include "helm.selectorLabels" . | nindent 4 }}
`

	got := dedupeSelectorLabels(input)

	assert.NotContains(t, got, "app.kubernetes.io/name")
	assert.Contains(t, got, "control-plane: controller-manager")
	assert.Contains(t, got, `{{- include "helm.selectorLabels" . | nindent 4 }}`)
}

func TestDedupeSelectorLabels_WhenInstanceLabelIsLiteral_RemovesIt(t *testing.T) {
	input := `  selector:
    app.kubernetes.io/name: sreportal
    app.kubernetes.io/instance: sreportal
    control-plane: controller-manager
    {{- include "helm.selectorLabels" . | nindent 4 }}
`

	got := dedupeSelectorLabels(input)

	assert.NotContains(t, got, "app.kubernetes.io/name: sreportal")
	assert.NotContains(t, got, "app.kubernetes.io/instance: sreportal")
	assert.Contains(t, got, "control-plane: controller-manager")
}

func TestDedupeSelectorLabels_WhenOnlyHelperIsPresent_ReturnsUnchanged(t *testing.T) {
	input := `  selector:
    matchLabels:
      control-plane: controller-manager
    {{- include "helm.selectorLabels" . | nindent 6 }}
`

	got := dedupeSelectorLabels(input)

	assert.Equal(t, input, got)
}

func TestDedupeSelectorLabels_WhenLiteralLabelHasNoHelper_ReturnsUnchanged(t *testing.T) {
	input := `  selector:
    matchLabels:
      app.kubernetes.io/name: sreportal
      control-plane: controller-manager
`

	got := dedupeSelectorLabels(input)

	assert.Equal(t, input, got)
}

func TestDedupeSelectorLabels_WhenAlreadyDeduped_ReturnsUnchanged(t *testing.T) {
	input := `  selector:
    matchLabels:
      app.kubernetes.io/name: sreportal
      control-plane: controller-manager
    {{- include "helm.selectorLabels" . | nindent 6 }}
`

	got := dedupeSelectorLabels(input)

	assert.Equal(t, got, dedupeSelectorLabels(got))
	assert.NotContains(t, got, "app.kubernetes.io/name: sreportal")
}

func TestDedupeSelectorLabels_WhenTemplateHasNoSelectorLabels_ReturnsUnchanged(t *testing.T) {
	input := `metadata:
  name: {{ include "helm.fullname" . }}-webhook-service
  labels:
    control-plane: controller-manager
  {{- include "helm.labels" . | nindent 4 }}
`

	got := dedupeSelectorLabels(input)

	assert.Equal(t, input, got)
}

func TestInjectUIModeEnv_WhenAbsent_AppendsClassicDefault(t *testing.T) {
	input := `        - name: SREPORTAL_CONTROLLER_SA
          value: system:serviceaccount:{{ .Release.Namespace }}:{{ include "helm.serviceAccountName" . }}`

	got, err := injectUIModeEnv(input)
	require.NoError(t, err)

	assert.Contains(t, got, "- name: SREPORTAL_UI")
	assert.Contains(t, got, `{{ .Values.ui | default "classic" | quote }}`)
}

func TestInjectUIModeEnv_WhenAlreadyPresent_ReturnsUnchanged(t *testing.T) {
	input := `        - name: SREPORTAL_UI
          value: {{ .Values.ui | default "classic" | quote }}`

	got, err := injectUIModeEnv(input)
	require.NoError(t, err)

	assert.Equal(t, input, got)
}

func TestInjectUIModeEnv_WhenLiteralClassic_ReplacesWithHelmValue(t *testing.T) {
	input := `        - name: SREPORTAL_UI
          value: classic`

	got, err := injectUIModeEnv(input)
	require.NoError(t, err)

	assert.Contains(t, got, `{{ .Values.ui | default "classic" | quote }}`)
	assert.NotContains(t, got, "value: classic")
}

func TestInjectUIModeEnv_WhenHelmifyGenerated_ReplacesWithUIValue(t *testing.T) {
	input := `        - name: SREPORTAL_UI
          value: {{ quote .Values.controllerManager.manager.env.sreportalUi }}`

	got, err := injectUIModeEnv(input)
	require.NoError(t, err)

	assert.Contains(t, got, `{{ .Values.ui | default "classic" | quote }}`)
	assert.NotContains(t, got, "controllerManager.manager.env.sreportalUi")
}

func TestInjectUIModeValue_WhenAbsent_AppendsClassic(t *testing.T) {
	input := "kubernetesClusterDomain: cluster.local\n"

	got := injectUIModeValue(input)

	assert.Contains(t, got, "ui: classic\n")
}

func TestInjectUIModeValue_WhenAlreadyPresent_ReturnsUnchanged(t *testing.T) {
	input := "kubernetesClusterDomain: cluster.local\nui: restyle\n"

	got := injectUIModeValue(input)

	assert.Equal(t, input, got)
}

func TestInjectUIModeValue_WhenHelmifyEnvPresent_RemovesGeneratedEnv(t *testing.T) {
	input := "controllerManager:\n  manager:\n    env:\n      sreportalUi: classic\n    image:\n      tag: 1.40.2\n"

	got := injectUIModeValue(input)

	assert.NotContains(t, got, "sreportalUi: classic")
	assert.Contains(t, got, "ui: classic\n")
}

func TestInjectUIModeEnv_WhenNoAnchor_ReturnsError(t *testing.T) {
	input := `        - name: SOMETHING_ELSE
          value: x`

	_, err := injectUIModeEnv(input)

	assert.ErrorIs(t, err, errUIModeAnchorNotFound)
}

func TestInjectUIModeEnv_WhenHandEdited_ReturnsUnchanged(t *testing.T) {
	input := `        - name: SREPORTAL_UI
          value: restyle`

	got, err := injectUIModeEnv(input)
	require.NoError(t, err)

	assert.Equal(t, input, got)
}

func TestPatchFileE_TransformError_LeavesFileUnchanged(t *testing.T) {
	path := filepath.Join(t.TempDir(), "deployment.yaml")
	original := "        - name: SOMETHING_ELSE\n          value: x\n"
	require.NoError(t, os.WriteFile(path, []byte(original), 0o644))

	err := patchFileE(path, injectUIModeEnv)

	require.ErrorIs(t, err, errUIModeAnchorNotFound)
	assert.Contains(t, err.Error(), path)
	data, readErr := os.ReadFile(path)
	require.NoError(t, readErr)
	assert.Equal(t, original, string(data))
}

func TestInjectUIModeValue_RunTwice_IsIdempotent(t *testing.T) {
	once := injectUIModeValue("kubernetesClusterDomain: cluster.local\n")

	assert.Equal(t, once, injectUIModeValue(once))
	assert.Equal(t, 1, strings.Count(once, "\nui: classic\n"))
}
