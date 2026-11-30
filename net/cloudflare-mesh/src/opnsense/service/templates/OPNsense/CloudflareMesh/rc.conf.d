{% if not helpers.empty('OPNsense.CloudflareMesh.general.enabled') %}
cloudflaremesh_enable="YES"
{% else %}
cloudflaremesh_enable="NO"
{% endif %}
