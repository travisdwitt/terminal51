#!/bin/bash
# Remove blood effect loop at line 679-681
sed -i '' '679,681d' main.go

# Remove blood effect loops at lines 1918-1920 and 1950-1952 (adjust line numbers after first deletion)
sed -i '' '1915,1917d' main.go
sed -i '' '1944,1946d' main.go

# Fix bounceMarkers reference (replace with touchedCells check)
sed -i '' 's/m\.bounceMarkers\[y\]\[x\]/m.touchedCells[y][x] != ""/' main.go

# Fix FollowPiece references (replace with Color field)
sed -i '' 's/m\.confetti\[j\]\.FollowPiece == -2/m.confetti[j].Color == "yellow"/' main.go
sed -i '' 's/m\.confetti\[j\]\.FollowPiece == -3/m.confetti[j].Color == "white"/' main.go

echo "Cleanup complete!"
