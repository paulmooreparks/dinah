// CI samples two distinct skin geometries unless the changed paths or nightly require the full matrix.
function selectSkins(skins, scope = process.env.DINAH_APPEARANCE_SCOPE || 'full') {
  if (scope === 'full') return skins;
  if (scope !== 'sample') throw new Error('Unknown appearance scope: ' + scope);
  const id = skin => typeof skin === 'string' ? skin : skin.id;
  const wanted = ['standard', 'bevel'];
  if (!wanted.every(name => skins.some(skin => id(skin) === name))) throw new Error('The two-skin sample requires Standard and Bevel.');
  return skins.filter(skin => wanted.includes(id(skin)));
}
module.exports = { selectSkins };
