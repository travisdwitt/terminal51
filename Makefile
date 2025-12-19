TARGET = rail_shooter
SOURCE = main.go

$(TARGET): $(SOURCE) go.mod
	go build -o $(TARGET) $(SOURCE)

clean:
	rm -f $(TARGET)

.PHONY: clean

install:
	cp $(TARGET) /usr/local/bin/

uninstall:
	rm -f /usr/local/bin/$(TARGET)

.PHONY: install uninstall