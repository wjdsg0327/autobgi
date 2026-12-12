// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 复用望月客户端的原始展示规则，来源与许可见本目录 LICENSE。
export function historyItems(snapshots) {
    const items = [];
    const sessions = new Map();
    for (const [index, snapshot] of snapshots.entries()){
        const { session } = snapshot;
        if (session === null) {
            items.push({
                kind: "snapshot",
                snapshot,
                index
            });
            continue;
        }
        const known = sessions.get(session);
        if (known) {
            known.oldest = snapshot;
            known.live ||= snapshot.live;
            known.review ||= snapshot.review;
            continue;
        }
        const item = {
            kind: "session",
            session,
            newest: snapshot,
            oldest: snapshot,
            live: snapshot.live,
            review: snapshot.review
        };
        sessions.set(session, item);
        items.push(item);
    }
    return items;
}
