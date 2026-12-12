import { allStars, currentStygian } from "../../domain/challenges.js";
import { abyssBlessing, abyssStart, STYGIAN_SEASONS, theaterCast, theaterEnd, theaterLevelName } from "../../domain/overviewData.js";
import { text } from "../../i18n.js";
import { currentAbyssPeriod, fightTime, stygianSummary, theaterActs, timeLeft } from "./challenges.js";
const t = text.challenges;
export function challengeRows(account, takenAt, now) {
    return [
        abyss(account, now),
        theater(account, now),
        stygian(account, takenAt, now)
    ];
}
function notRead(name) {
    return {
        name,
        facts: [
            {
                value: text.snapshot.notRead
            }
        ],
        teams: []
    };
}
function abyss(account, now) {
    const running = account.tasks?.abyss;
    if (!running) return notRead(t.abyss);
    const period = currentAbyssPeriod(account.endgame?.abyss, running.start, abyssStart);
    const facts = [
        {
            label: t.best,
            value: String(running.stars),
            star: true,
            tip: t.stars(running.stars, running.maxStars)
        }
    ];
    if (period) facts.push({
        label: t.deepest,
        value: t.floorChamber(period.floor, period.chamber)
    });
    return {
        name: t.abyss,
        left: timeLeft(running.end, now),
        start: running.start,
        end: running.end,
        facts,
        done: allStars(running.stars, running.maxStars),
        blessing: abyssBlessing(running.start),
        teams: period?.picked.length ? [
            period.picked
        ] : []
    };
}
function theater(account, now) {
    const record = account.endgame?.theater;
    if (!record) return notRead(t.theater);
    const end = theaterEnd(record.season);
    const period = {
        left: timeLeft(end, now),
        start: theaterEnd(record.season - 1),
        end
    };
    const cast = theaterCast(record.season);
    if (record.acts === 0) {
        return {
            name: t.theater,
            ...period,
            facts: [
                {
                    value: t.notStarted
                }
            ],
            cast,
            teams: []
        };
    }
    const level = record.level === undefined ? undefined : theaterLevelName(record.level);
    const act = t.theaterAct(record.acts);
    return {
        name: t.theater,
        ...period,
        facts: [
            {
                label: t.best,
                value: level ? `${level} ${act}` : act,
                tip: t.stars(record.stars, record.maxStars)
            }
        ],
        done: allStars(record.stars, record.maxStars),
        acts: theaterActs(record),
        cast,
        teams: []
    };
}
function stygian(account, takenAt, now) {
    const records = account.endgame?.stygian;
    const { end, record, cleared } = currentStygian(records, STYGIAN_SEASONS, takenAt);
    const earlier = STYGIAN_SEASONS.map((season)=>season.end).filter((other)=>end !== undefined && other < end);
    const period = {
        left: timeLeft(end, now),
        start: earlier.length > 0 ? Math.max(...earlier) : undefined,
        end
    };
    if (!record) {
        const note = !account.endgame ? text.snapshot.notRead : records ? t.notStarted : t.stygianMissing;
        return {
            name: t.stygian,
            ...period,
            facts: [
                {
                    value: note
                }
            ],
            teams: []
        };
    }
    const { done, total, fastest, totalTime } = stygianSummary(record);
    const facts = [
        {
            label: t.best,
            value: t.stygianDifficulty(record.difficulty),
            tip: t.stygianNote(done, total)
        }
    ];
    if (fastest !== undefined) facts.push({
        label: t.fastest,
        value: t.seconds(fastest)
    });
    if (totalTime !== undefined) facts.push({
        label: t.totalTime,
        value: fightTime(totalTime)
    });
    if (done < total) facts.push({
        value: t.stygianNote(done, total)
    });
    return {
        name: t.stygian,
        ...period,
        facts,
        done: cleared,
        teams: record.fights.map((fight)=>fight.team).filter((team)=>team.length > 0)
    };
}
