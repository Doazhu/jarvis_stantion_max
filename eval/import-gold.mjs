import {createHash} from 'node:crypto';
import {forbidden, key, read} from './data.mjs';

const routes = new Map([
    ['yandex_services', 'yandex'], ['smart_home', 'yandex'], ['bluetooth', 'yandex'], ['repeat', 'yandex'],
    ['local_playback', 'llm'], ['tv_video', 'llm'], ['assistant', 'llm'],
    ['compound', null], ['unclear', null],
]);
const [labelPath, ...phrasePaths] = process.argv.slice(2);
if (!labelPath || phrasePaths.length === 0) throw new Error('Укажите слепую разметку и исходные батчи');
const byBlindID = new Map();
for (const path of phrasePaths) {
    for (const {id, group, text} of read(path)) {
        const blindID = createHash('sha256').update('goat-blind' + id).digest('hex').slice(0, 10);
        if (byBlindID.has(blindID)) throw new Error('Конфликт слепых ID');
        byBlindID.set(blindID, {group, text});
    }
}
const seen = new Set();
let added = 0;
let skipped = 0;
for (const label of read(labelPath)) {
    const {id} = label;
    const rule = label.class ?? label.label;
    const row = byBlindID.get(id);
    if (!row || !routes.has(rule) || seen.has(id)) throw new Error('Слепая метка: неизвестный, дублирующийся ID или класс ' + id);
    seen.add(id);
    if (!key(row.text) || forbidden(row.text)) {
        skipped++;
        console.error(id + '\tprivacy-pattern-or-empty');
        continue;
    }
    console.log(JSON.stringify({id, group: row.group, text: row.text, expect: {rule, route: routes.get(rule)}, source: 'synthetic/deepseek+blind-gold'}));
    added++;
}
console.error(JSON.stringify({added, skipped, pool: byBlindID.size, labeled: seen.size}));
