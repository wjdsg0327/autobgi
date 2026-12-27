// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Capybara_sea
// 望月 v0.8.4：合并角色和队伍需求。许可见 ../../upstream/LICENSE。
import { gearInParty } from "./gearParties.js";
import { partyGear } from "./gearParty.js";
import { placesOf, suggestedFive } from "./gearTeam.js";
import { teamGear } from "./gearTeamSearch.js";
function usedOf(account, gear, options, parties) {
  const { place } = placesOf(account.artifacts);
  const used = /* @__PURE__ */ new Map();
  const add = ({ members }) => {
    for (const member of members) {
      for (const artifact of suggestedFive(member)) {
        const at = place(artifact);
        used.set(at, (used.get(at) ?? /* @__PURE__ */ new Set()).add(member.character.key));
      }
    }
  };
  add(teamGear(account, gear, options));
  for (const party of parties) {
    const found = partyGear(account, gearInParty(gear, party), party, options);
    if (found)
      add(found.team);
  }
  return [...used].map(([at, keys]) => [at, [...keys]]);
}
export {
  usedOf
};
