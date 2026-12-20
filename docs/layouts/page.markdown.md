{{- /*
  Hextra's Markdown output of a page, with a service page's generated config
  reference in place of the service-config shortcode. The theme prints the
  page's source as written, which would leave the shortcode call in place of
  the URL fields and query parameters.
*/ -}}
{{- $content := .RawContent -}}
{{- with .Resources.Get "config.md" -}}
  {{- $content = replace $content "{{% service-config %}}" .RawContent -}}
{{- end -}}
{{- .Title | replaceRE "\n" " " | printf "# %s" }}
{{ $content }}
