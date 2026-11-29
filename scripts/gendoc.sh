#!/usr/bin/env bash
set -euo pipefail

# Generate HTML documentation from Go packages using gomarkdoc + pandoc
# Usage: ./scripts/gendoc.sh [output_dir]

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$REPO_ROOT"

OUTPUT_DIR="${1:-docs/html}"
mkdir -p "$OUTPUT_DIR"

echo "Generating markdown documentation with gomarkdoc..."

# Get all packages under tests/
PACKAGES=$(go list ./tests/... | grep -v "_test$" | sort -u)

for pkg in $PACKAGES; do
    # Convert package path to relative path for output
    rel_path="${pkg#github.com/blanketops/environments-tests/}"
    out_file="$OUTPUT_DIR/${rel_path//\//_}.md"

    echo "  $pkg -> $out_file"
    gomarkdoc --output "$out_file" "$pkg" 2>/dev/null || echo "    (skipped: no exported symbols)"
done

# Create index.md
cat > "$OUTPUT_DIR/index.md" <<'EOF'
# BlanketOps Environments Tests — API Documentation

Auto-generated from Go source code.

## Packages

EOF

# Add links to index
for pkg in $PACKAGES; do
    rel_path="${pkg#github.com/blanketops/environments-tests/}"
    file_name="${rel_path//\//_}.md"
    echo "- [$rel_path]($file_name)" >> "$OUTPUT_DIR/index.md"
done

echo "Converting markdown to HTML with pandoc..."

# Convert each markdown file to HTML
for md_file in "$OUTPUT_DIR"/*.md; do
    [ -f "$md_file" ] || continue
    html_file="${md_file%.md}.html"
    pandoc "$md_file" \
        --from gfm \
        --to html5 \
        --standalone \
        --css=/dev/null \
        --metadata title="$(basename "${md_file%.md}")" \
        --output "$html_file" 2>/dev/null || echo "  Failed: $md_file"
done

# Create a simple index.html with navigation
cat > "$OUTPUT_DIR/index.html" <<'EOF'
<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>BlanketOps Environments Tests — API Documentation</title>
    <style>
        body { font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif; max-width: 900px; margin: 0 auto; padding: 2rem; line-height: 1.6; }
        h1 { color: #1a1a2e; border-bottom: 2px solid #0066cc; padding-bottom: 0.5rem; }
        h2 { color: #16213e; margin-top: 2rem; }
        a { color: #0066cc; text-decoration: none; }
        a:hover { text-decoration: underline; }
        ul { padding-left: 1.5rem; }
        li { margin: 0.5rem 0; }
        code { background: #f4f4f4; padding: 0.2rem 0.4rem; border-radius: 3px; font-family: "SF Mono", Monaco, monospace; }
        .pkg-list { columns: 2; -webkit-columns: 2; -moz-columns: 2; }
        @media (max-width: 600px) { .pkg-list { columns: 1; } }
        footer { margin-top: 3rem; padding-top: 1rem; border-top: 1px solid #eee; color: #666; font-size: 0.9rem; }
    </style>
</head>
<body>
    <h1>BlanketOps Environments Tests — API Documentation</h1>
    <p>Auto-generated from Go source code. <a href="https://github.com/blanketops/environments-tests">Repository</a></p>

    <h2>Packages</h2>
    <ul class="pkg-list">
EOF

# Add package links to index.html
for pkg in $PACKAGES; do
    rel_path="${pkg#github.com/blanketops/environments-tests/}"
    file_name="${rel_path//\//_}.html"
    echo "        <li><a href=\"$file_name\"><code>$rel_path</code></a></li>" >> "$OUTPUT_DIR/index.html"
done

cat >> "$OUTPUT_DIR/index.html" <<'EOF'
    </ul>

    <footer>
        Generated with <a href="https://github.com/princjef/gomarkdoc">gomarkdoc</a> + <a href="https://pandoc.org/">pandoc</a>
    </footer>
</body>
</html>
EOF

echo "Documentation generated in $OUTPUT_DIR"
echo "Open $OUTPUT_DIR/index.html in a browser"