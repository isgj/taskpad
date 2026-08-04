(() => {
  try {
    const savedTheme = localStorage.getItem('taskpad.theme');
    document.documentElement.dataset.theme =
      savedTheme === 'light' || savedTheme === 'dark' ? savedTheme : 'system';
  } catch {
    document.documentElement.dataset.theme = 'system';
  }
})();
