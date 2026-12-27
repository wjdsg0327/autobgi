// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 望月 v0.8.4：按请求分派配装任务并压缩圣遗物引用。许可见 ../../upstream/LICENSE。
import { setPresets } from "./gear.js";
import { partyGear } from "./gearParty.js";
import { seedsOf } from "./gearSeedSearch.js";
import { packSeeds } from "./gearSeeds.js";
import { packSolo } from "./gearSolo.js";
import { soloGear, soloMarks } from "./gearSoloSearch.js";
import { packTeam } from "./gearTeam.js";
import { buildGoals, teamGear } from "./gearTeamSearch.js";
import { hopesOf, reachOf } from "./gearTidy.js";
import { wearers } from './artifactValue.js'
import { gearInParty } from './gearParties.js'
import { usedOf } from "./gearUsed.js";
function answerTo(ask) {
  const { account, gear } = ask;
  switch (ask.job) {
    case "team":
      return packTeam(teamGear(account, gear, ask.options), account.artifacts);
    case "party": {
      const party = partyGear(account, gearInParty(gear, ask.party), ask.party, ask.options);
      return party ? { ...party, team: packTeam(party.team, account.artifacts) } : null;
    }
    case "goals": {
      // 未拥有角色仅在方案编辑时使用零命模板列出可选条目。
      const template = { key: ask.character, level: 90, ascension: 6, constellation: 0, talent: { auto: 9, skill: 9, burst: 9 } }
      const characters = account.characters.some(c => c.key === ask.character) ? account.characters : [template, ...account.characters]
      return buildGoals({ ...account, characters }, gear, ask.character, ask.options)
    }
    case "solo": {
      const tries = ask.tries.flatMap((place) => account.artifacts[place] ?? []);
      const solo = soloGear(account, gear, ask.character, ask.options, tries);
      return solo ? packSolo(solo, account.artifacts) : null;
    }
    case "marks":
      return soloMarks(account, gear, ask.characters, ask.options);
    case "seeds": {
      const seeds = seedsOf(account, gear, ask.character);
      return seeds ? packSeeds(seeds, account.artifacts) : null;
    }
    // 批量搜索复用同一份账号与伤害规则，避免为每个角色建立线程。
    case 'potential':
      return ask.characters.flatMap(character => {
        const found = seedsOf(account, gear, character)
        return found ? [{ character, ...packSeeds(found, account.artifacts) }] : []
      })
    case 'tidy': {
      const used = new Map(usedOf(account, gear, ask.options, ask.teams))
      const reach = new Map(reachOf(account, gear.weights, ask.characters, ask.grade))
      const hopes = hopesOf(ask.characters.flatMap(character => {
        const found = seedsOf(account, gear, character)
        return found ? [{ character, ...found }] : []
      }), 0.05)
      const all = wearers(account, gear.weights)
      return account.artifacts.map((piece, i) => {
        let value = 0, by
        for (const { scorer, character } of all) {
          const score = scorer.score(piece)
          if (score > value) { value = score; by = character.key }
        }
        return { value, by, reach: reach.get(i), hope: hopes.get(piece), used: used.get(i) }
      })
    }
    case "used":
      return usedOf(account, gear, ask.options, ask.teams);
    case "reach":
      return reachOf(account, gear.weights, ask.characters, ask.grade);
  }
}
self.onmessage = ({ data }) => {
  const reply = (message) => self.postMessage(message);
  try {
    setPresets(data.presets);
    reply({ answer: answerTo(data) });
  } catch (error) {
    reply({ error: error instanceof Error ? error.message : String(error) });
  }
};
