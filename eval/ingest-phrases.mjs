import {forbidden, key, read} from './data.mjs';

const baseline = read(new URL('corpus/snapshot/legacy.ndjson', import.meta.url));
const seen = new Map(baseline.map(r => [key(r.text), r]));
const ids = new Set(baseline.map(r => r.id));
const rules = new Map(baseline.map(r => [r.expect.rule, r.expect.route]));
const skipped = {};
const skip = (id, why) => {
    skipped[why] = (skipped[why] ?? 0) + 1;
    console.error(`${id}\t${why}`);
};
let added = 0;
for (const path of process.argv.slice(2)) {
    for (const {id, group, text, expect} of read(path)) {
        if (ids.has(id)) throw new Error(`Повтор ID: ${id}`);
        ids.add(id);
        const k = key(text);
        if (!k || !rules.has(expect.rule) || rules.get(expect.rule) !== expect.route) { skip(id, 'out-of-static-scope'); continue; }
        if (forbidden(text)) { skip(id, 'privacy-pattern'); continue; }
        if (seen.has(k)) {
            const prior = seen.get(k);
            if (prior.expect.rule !== expect.rule || prior.expect.route !== expect.route) {
                skip(`${id}/${prior.id}`, 'conflicting-duplicate'); continue;
            }
            skip(`${id}/${prior.id}`, 'duplicate'); continue;
        }
        const sample = {id, group, text, expect, source: 'synthetic/deepseek+engine-snapshot'};
        seen.set(k, sample);
        added++;
        console.log(JSON.stringify(sample));
    }
}
console.error(JSON.stringify({added, total: seen.size, skipped}));
