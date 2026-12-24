"""The release of one of our own tools a play installs (Plan 00299): the adapter of helpers/tool_release.

`lookup('tool_release', root_dir ~ '/files/usr/local/share/ccy/ccy-release.pin')`

The term is the tool's pin, by its path, so whatever reads a play for the files it depends on finds
the pin there. This file decides nothing: `ansible` is not importable by the interpreter that runs
this repository's tests, so every decision is in the helper, which they test.
"""

from __future__ import annotations

import os
import sys
from pathlib import Path

import yaml
from ansible.errors import AnsibleError
from ansible.plugins.lookup import LookupBase

# The checkout, from this file's own location and never the working directory.
_ROOT = os.path.dirname(os.path.dirname(os.path.realpath(__file__)))

DOCUMENTATION = """
    name: tool_release
    short_description: The release of one of our own tools to install, as its pin gives it
    description:
      - Reads the tool's pin while tool_ranges_enabled in vars/tool-ranges.yml is false or that
        file is absent, and this host's tool lock when it is true.
    options:
      _terms:
        description: The path of the tool's pin file.
        required: true
"""


class LookupModule(LookupBase):
    def run(self, terms, variables=None, **kwargs):
        if _ROOT not in sys.path:
            sys.path.insert(0, _ROOT)
        from helpers.tool_release import release  # found through the path set above

        try:
            return [release.for_pin(Path(term), Path(_ROOT), os.environ, _load) for term in terms]
        except release.ToolReleaseError as err:
            raise AnsibleError(str(err)) from err


def _load(text):
    try:
        return yaml.safe_load(text)
    except yaml.YAMLError as err:
        raise ValueError(str(err)) from err
