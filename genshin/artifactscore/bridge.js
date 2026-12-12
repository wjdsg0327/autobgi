// 评分沙箱只实现喵喵评分依赖的内存模型，模块、角色和套装数据均来自同一份已验证快照。
'use strict';
var __abgiRegister, __abgiInit, __abgiScore, __abgiValidate;
(function () {
  const factories = Object.create(null);
  const modules = Object.create(null);
  const elements = { pyro: '火', hydro: '水', anemo: '风', electro: '雷', dendro: '草', cryo: '冰', geo: '岩' };
  // 元素别名沿用上游 Elem 的映射语义，面板通常已经传入标准英文键。
  const elementMap = {
    pyro: 'pyro', 火: 'pyro', 纳塔: 'pyro', hydro: 'hydro', 水: 'hydro', 枫丹: 'hydro',
    anemo: 'anemo', 风: 'anemo', 蒙德: 'anemo', electro: 'electro', 雷: 'electro', 电: 'electro', 雷电: 'electro', 稻妻: 'electro',
    dendro: 'dendro', 草: 'dendro', 须弥: 'dendro', cryo: 'cryo', 冰: 'cryo', 至冬: 'cryo', geo: 'geo', 岩: 'geo', 璃月: 'geo'
  };
  const characters = Object.create(null);
  const charactersById = Object.create(null);
  const charactersByName = Object.create(null);
  const setByName = Object.create(null);
  const setByAlias = Object.create(null);
  const pieceByName = Object.create(null);
  let artifactMeta;
  let markModel;

  // 集合方法遵循 lodash 的遍历顺序、稳定排序和 false 中止语义，保证同权重词条的次序一致。
  const lodash = {
    forEach(collection, callback) {
      if (collection == null) return collection;
      for (const key of Object.keys(collection)) {
        const index = Array.isArray(collection) ? Number(key) : key;
        if (callback(collection[key], index, collection) === false) break;
      }
      return collection;
    },
    extend: Object.assign,
    mapValues(collection, callback) {
      const result = {};
      lodash.forEach(collection, (value, key) => { result[key] = callback(value, key, collection); });
      return result;
    },
    sortBy(collection, iteratee) {
      const values = Array.isArray(collection) ? collection.slice() : Object.keys(collection).map(key => collection[key]);
      const get = typeof iteratee === 'function' ? iteratee : value => value[iteratee];
      return values.map((value, index) => ({ value, index, order: get(value) })).sort((a, b) => {
        if (a.order === b.order) return a.index - b.index;
        if (a.order === undefined) return 1;
        if (b.order === undefined) return -1;
        return a.order < b.order ? -1 : 1;
      }).map(entry => entry.value);
    }
  };

  // 数值格式保持喵喵默认三位分组和小数显示规则，不在评分公式中进行额外四舍五入。
  const Format = {
    comma(num, fix = 0) {
      num = parseFloat((num * 1).toFixed(fix));
      const parts = String(num).split('.');
      const integer = parts[0].replace(/\d(?=(\d{3})+$)/g, '$&,');
      return integer + (fix > 0 ? '.' + (parts[1] || '0'.repeat(fix)) : '');
    },
    pct(num, fix = 1) { return (num * 1).toFixed(fix) + '%'; },
    eachElem(callback) { Object.keys(elements).forEach(key => callback(key, elements[key])); },
    isElem(key) { return Object.prototype.hasOwnProperty.call(elementMap, key); },
    sameElem(left, right) { return elementMap[left] === elementMap[right]; }
  };
  const Data = {
    getData(source, fields) {
      const result = {};
      for (const field of fields.split(',')) {
        const pair = field.trim().split(':');
        if (source[pair[0]] !== undefined) result[pair[1] || pair[0]] = source[pair[0]];
      }
      return result;
    }
  };
  const Meta = {
    getMeta(game, type, key) {
      if (game !== 'gs' || type !== 'arti' || !artifactMeta) throw new Error('不支持的评分元数据 ' + game + '/' + type);
      return key ? artifactMeta[key] : artifactMeta;
    }
  };
  const Artifact = {
    get(arti) {
      const info = { name: arti.name, abbr: arti.name, set: arti.set, img: arti.img || '' };
      return { getData(fields) { return Data.getData(info, fields); } };
    }
  };

  // 模块仅能从注册工厂或这三个白名单适配对象加载，不存在宿主 require、文件或网络入口。
  modules.lodash = { default: lodash };
  modules['#miao'] = { Data, Format, Meta };
  modules['#miao.models'] = { Artifact };
  function load(name) {
    if (Object.prototype.hasOwnProperty.call(modules, name)) return modules[name];
    if (!Object.prototype.hasOwnProperty.call(factories, name)) throw new Error('缺少评分模块 ' + name);
    const exports = Object.create(null);
    modules[name] = exports;
    factories[name](exports, load, lazyDefault);
    return exports;
  }
  function lazyDefault(name) {
    // 默认导入代理延迟取值，支持上游 ArtisMark 和 ArtisMarkCfg 相互引用。
    return new Proxy(function () {}, {
      get(target, key) { return load(name).default[key]; },
      apply(target, self, args) { return Reflect.apply(load(name).default, self, args); }
    });
  }
  __abgiRegister = function (name, factory) {
    if (Object.prototype.hasOwnProperty.call(factories, name) || Object.prototype.hasOwnProperty.call(modules, name)) {
      throw new Error('重复评分模块 ' + name);
    }
    factories[name] = factory;
  };

  // 根据套装全名、简称、别名和原始编号建立索引，套装判断继续使用上游的二件和四件语义。
  function initializeSets(source, aliases) {
    lodash.forEach(source, data => {
      const info = { name: data.name, abbr: aliases.setAbbr[data.name] || data.name };
      setByName[info.name] = info;
      setByAlias[info.name] = info;
      setByAlias[String(data.id)] = info;
      setByAlias[info.abbr] = info;
      for (const alias of String(aliases.setAlias[data.name] || '').split(',')) {
        if (alias) setByAlias[alias] = info;
      }
      lodash.forEach(data.idxs, (piece, position) => {
        if (!piece.name) return;
        pieceByName[piece.name] = { set: data.name, pos: Number(position), name: piece.name };
        if (piece.id) setByAlias[String(piece.id).slice(0, 2)] = info;
      });
    });
  }

  // 圣遗物模型保留一到五的位置键，避免数组下标零造成主词条和套装判断偏移。
  function makeArtis(list) {
    const artis = {};
    for (const original of list || []) {
      const arti = Object.assign({}, original);
      const piece = pieceByName[arti.name];
      arti.pos = Number(arti.pos || (piece && piece.pos));
      if (!(arti.pos >= 1 && arti.pos <= 5)) throw new Error('无效的圣遗物位置 ' + arti.pos);
      if (artis[arti.pos]) throw new Error('重复的圣遗物位置 ' + arti.pos);
      const set = setByAlias[String(arti.setName || arti.set || (piece && piece.set) || '')];
      arti.set = set ? set.name : String(arti.setName || arti.set || '');
      arti.main = Object.assign({}, arti.main || {});
      // 兼容现有米游社面板使用的 pyroDmg 等元素主词条键。
      if (String(arti.main.key || '').endsWith('Dmg')) arti.main.key = arti.main.key.slice(0, -3);
      arti.attrs = arti.attrs || [];
      artis[arti.pos] = arti;
    }
    artis.forEach = function (callback) {
      for (let position = 1; position <= 5; position++) {
        if (artis[position] && artis[position].name) callback(artis[position], position);
      }
    };
    artis.getMainAttr = function (position = '') {
      if (position) return artis[position] && artis[position].main.key;
      const result = {};
      artis.forEach((arti, index) => { result[index] = arti.main.key; });
      return result;
    };
    artis.getSetData = function () {
      const counts = {}, sets = {}, names = [], imgs = [], abbrs = [];
      artis.forEach(arti => { counts[arti.set] = (counts[arti.set] || 0) + 1; });
      for (const name of Object.keys(counts)) {
        if (counts[name] < 2) continue;
        const count = counts[name] >= 4 ? 4 : 2;
        const set = setByName[name] || { name, abbr: name };
        sets[name] = count;
        names.push(name);
        abbrs.push(set.abbr + count, name + count);
      }
      return { sets, names, imgs, abbrs };
    };
    artis.isAttr = function (check, positions = '') {
      const attrs = String(check).split(',');
      for (const position of String(positions || '3,4,5').split(',')) {
        const key = artis.getMainAttr(position);
        if (!attrs.some(attr => attr === key || (Number(position) === 4 && attr === 'dmg' && Format.isElem(key)))) return false;
      }
      return true;
    };
    artis.is = function (check, positions = '') {
      if (positions) return artis.isAttr(check, positions);
      const abbrs = artis.getSetData().abbrs;
      return String(check).split(',').some(name => abbrs.includes(name));
    };
    return artis;
  }

  // ID 优先识别改名角色，旅行者按当前元素取元数据，并共用旅行者的动态评分函数。
  function resolveCharacter(input) {
    const id = Number(input.id);
    const isTraveler = id === 10000005 || id === 10000007 || id === 20000000 || input.name === '旅行者';
    let entry;
    if (isTraveler) entry = characters['resources/meta-gs/character/旅行者/' + input.elem + '/data.json'] || charactersByName['旅行者'];
    else entry = charactersById[id] || charactersByName[input.name];
    const data = entry ? entry.data : { name: input.name || String(id), abbr: input.name || String(id), baseAttr: input.baseAttr };
    const rulePath = isTraveler ? 'resources/meta-gs/character/旅行者/artis.js' : entry && entry.path.replace(/data\.json$/, 'artis.js');
    return {
      game: 'gs', isGs: true, isTraveler,
      name: data.name, abbr: data.abbr || data.name,
      baseAttr: data.baseAttr || input.baseAttr,
      getArtisCfg() {
        if (!rulePath || !Object.prototype.hasOwnProperty.call(factories, rulePath)) return false;
        const rule = load(rulePath).default;
        if (typeof rule !== 'function') throw new Error('角色评分模块未导出函数 ' + rulePath);
        return rule;
      }
    };
  }

  // 输出保留原来的中文属性标题及数组结构，页面无需理解喵喵的模型内部字段。
  function displayAttr(attr) {
    if (!attr || !attr.key) return attr || {};
    const key = attr.key;
    const title = Format.isElem(key) ? elements[key] + '元素伤害加成' : (artifactMeta.attrMap[key] || {}).title || key;
    return Object.assign({}, attr, { key: title });
  }
  function score(input) {
    const profile = {
      isProfile: true, isGs: true, game: 'gs',
      id: Number(input.id), elem: input.elem || '', cons: Number(input.cons || 0),
      attr: input.attr || {}, weapon: Object.assign({ name: '', affix: 1 }, input.weapon || {}),
      char: resolveCharacter(input), artis: makeArtis(input.artis)
    };
    const result = markModel.getMarkDetail(profile, true);
    if (!Number.isFinite(result._mark)) throw new Error('上游评分结果不是有效数值');
    const pieces = [];
    for (let position = 1; position <= 5; position++) {
      const piece = result.artis[position];
      if (!piece) continue;
      if (!Number.isFinite(piece._mark)) throw new Error('上游单件评分不是有效数值');
      piece.set = piece.setName || profile.artis[position].set;
      piece.main = displayAttr(piece.main);
      piece.attrs = (piece.attrs || []).map(displayAttr);
      // 上游恰好七十分时没有评级；界面继续显示既有的 MAX 档位。
      if (!piece.markClass && piece._mark >= 70) piece.markClass = 'MAX';
      pieces.push(piece);
    }
    result.artis = pieces;
    result.sets = result.names || [];
    if (!result.markClass && result._mark >= 350) result.markClass = 'MAX';
    return result;
  }
  __abgiScore = function (json) { return JSON.stringify(score(JSON.parse(json))); };

  // 加载全部模块可及早发现新版本引入的不兼容依赖，激活快照前再逐角色实际执行评分。
  __abgiInit = function (json) {
    const data = JSON.parse(json);
    for (const entry of data.characters) {
      characters[entry.path] = entry;
      if (!charactersById[entry.data.id]) charactersById[entry.data.id] = entry;
      if (!charactersByName[entry.data.name] || entry.path.split('/').length === 5) charactersByName[entry.data.name] = entry;
    }
    const extra = load('resources/meta-gs/artifact/extra.js');
    const aliases = load('resources/meta-gs/artifact/alias.js');
    const weights = load('resources/meta-gs/artifact/artis-mark.js');
    artifactMeta = Object.assign({}, extra, { usefulAttr: weights.usefulAttr });
    initializeSets(data.artifactSets, aliases);
    for (const name of data.modules) load(name);
    markModel = load('models/artis/ArtisMark.js').default;
    if (!markModel || typeof markModel.getMarkDetail !== 'function') throw new Error('上游未提供圣遗物评分函数');
  };
  __abgiValidate = function (path) {
    const entry = characters[path];
    if (!entry) throw new Error('角色校验数据不存在 ' + path);
    const data = entry.data;
    const input = {
      id: data.id, name: data.name, elem: data.elem === 'multi' ? 'anemo' : data.elem, cons: 0,
      weapon: { name: '', affix: 1, bonusKey: '' },
      attr: { hp: 30000, atk: 1800, def: 1000, mastery: 120, cpct: 60, cdmg: 120, recharge: 160 },
      artis: [
        { pos: 1, name: '校验生之花', level: 20, main: { key: 'hpPlus', value: 4780 }, attrs: [{ key: 'cpct', value: 7.8 }] },
        { pos: 2, name: '校验死之羽', level: 20, main: { key: 'atkPlus', value: 311 }, attrs: [{ key: 'cdmg', value: 15.5 }] },
        { pos: 3, name: '校验时之沙', level: 20, main: { key: 'atk', value: 46.6 }, attrs: [{ key: 'recharge', value: 13 }] },
        { pos: 4, name: '校验空之杯', level: 20, main: { key: 'dmg', value: 46.6 }, attrs: [{ key: 'mastery', value: 40 }] },
        { pos: 5, name: '校验理之冠', level: 20, main: { key: 'cpct', value: 31.1 }, attrs: [{ key: 'atkPlus', value: 38.9 }] }
      ]
    };
    score(input);
    return true;
  };
})();
