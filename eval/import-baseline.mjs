import {readFileSync} from 'node:fs';
import {key} from './data.mjs';

const root = new URL('../', import.meta.url);
const read = path => readFileSync(new URL(path, root), 'utf8');
const groups = JSON.parse(read('control-ui/src/corpus.json'));
const {rules} = JSON.parse(read('control-ui/src/testdata/routing.json'));
const seen = new Map();
const exact = new Set();
let index = 0;
for (const {name: group, rows} of groups) {
    for (const [text, label] of rows) {
        const {name: rule, route} = rules[Number(label)];
        const expect = {rule, route};
        const id = `base-${String(++index).padStart(4, '0')}`;
        const normalized = key(text);
        exact.add(text);
        const prior = seen.get(normalized);
        if (prior) {
            if (prior.expect.rule !== rule || prior.expect.route !== route) throw new Error(`Конфликт меток ${prior.id} / ${id}`);
            continue;
        }
        seen.set(normalized, {id, group, text, expect, source: 'legacy/control-ui/src/corpus.json'});
    }
}
for (const item of seen.values()) console.log(JSON.stringify(item));
console.error(`baseline_rows=${index} exact=${exact.size} normalized=${seen.size}`);
