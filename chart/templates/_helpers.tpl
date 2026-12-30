{{- define "mirror.browse" -}}
{{- $page := .Files.Get "files/browse.html" | replace "MIRROR_HOST" .Values.host -}}
{{- with .Values.contact -}}
{{- $page = $page | replace "</header>" (printf "<a href=\"mailto:%s\">%s</a>\n</header>" . .) -}}
{{- end -}}
{{- if .Values.stats.enabled -}}
{{- $page = $page | replace "</footer>" "<p><a href=\"/stats/\">Mirror statistics</a></p>\n</footer>" -}}
{{- end -}}
{{- $page -}}
{{- end }}

{{- define "mirror.rsyncd-conf" -}}
port = 8873
use chroot = no
lock file = /run/rsyncd/rsyncd.lock
motd file = /etc/rsyncd/motd
timeout = 300
read only = yes
refuse options = c delete
exclude = .mirror-sync.lock .~tmp~
max connections = {{ .Values.rsyncd.maxConnections }}
{{- range $name, $comment := .Values.mirrors }}

[{{ $name }}]
path = /srv/mirror/{{ $name }}
comment = {{ printf "..... %-77s|" $comment }}
{{- end }}
{{ end }}

{{- define "mirror.mounts" -}}
{{- range $name, $_ := .Values.mirrors }}
- name: {{ $name }}
  mountPath: /srv/mirror/{{ $name }}
  readOnly: true
{{- end }}
{{- end }}

{{- define "mirror.volumes" -}}
{{- range $name, $_ := .Values.mirrors }}
- name: {{ $name }}
  persistentVolumeClaim:
    claimName: {{ $name }}-ro
    readOnly: true
{{- end }}
{{- end }}

{{- define "mirror.motd" -}}
{{ tpl (.Files.Get "files/motd") . | trimSuffix "\n" }}
{{- end }}
