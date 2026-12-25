#!/bin/sh
cd "$(dirname "$0")"
{ cat 01_head.html; cat 02_core.js 03_docs.js 04_pages.js 05_reports.js 06_boot.js; printf '\n</script>\n</body>\n</html>\n'; } > ../web/index.html
