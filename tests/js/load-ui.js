const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

module.exports = function loadUI(context) {
  const project = path.join(__dirname, '..', '..');
  const template = fs.readFileSync(path.join(project, 'templates', 'partials', 'base.html'), 'utf8');
  const scripts = template.split('{{define "scripts"}}')[1].split('{{range .Scripts}}')[0];
  vm.createContext(context);
  for (const [, name] of scripts.matchAll(/\/static\/js\/core\/([^"/]+\.js)/g)) {
    if (name === 'api.js' || name === 'layout.js') continue;
    const source = fs.readFileSync(path.join(project, 'static', 'js', 'core', name), 'utf8');
    vm.runInContext(source, context, { filename: name });
  }
};
