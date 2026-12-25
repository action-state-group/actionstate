"""What a deal report page written by capsulectl hands the viewer, for the example tests (#3298)."""
import json

# The page's last script is this call; its last argument is the render options, as one JSON object. The unescaped
# quotes cannot occur inside a JSON string, so record text cannot spell it.
_RENDER = 'renderEvidenceGraph(window.__BUNDLE__, document.getElementById("app"), undefined, '


def render_options(html):
    """The render options of the page `html`: verifierReport, verifyCommand, countersignedCopy and the rest."""
    _, found, rest = html.rpartition(_RENDER)
    if not found:
        raise ValueError("this is not a capsulectl deal report page: it has no render call with options")
    return json.JSONDecoder().raw_decode(rest)[0]
