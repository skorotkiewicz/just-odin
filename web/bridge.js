addToLibrary({
  show_greeting__deps: ['$UTF8ToString'],
  show_greeting: (data, size) => {
    document.getElementById('output').textContent = UTF8ToString(data, size);
  },
});
